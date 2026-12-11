//go:build windows

package agentrun

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var updateAttribute = windows.NewLazySystemDLL("kernel32.dll").NewProc("UpdateProcThreadAttribute")

type conPTY struct {
	mu      sync.Mutex
	hpc     windows.Handle
	process windows.Handle
	exited  bool
	code    uint32
	in      *os.File
	out     *os.File
	done    chan struct{}
}

func coord(cols, rows uint16) windows.Coord {
	return windows.Coord{X: int16(cols), Y: int16(rows)}
}

func closeHandles(hs ...windows.Handle) {
	for _, h := range hs {
		_ = windows.CloseHandle(h)
	}
}

func startConsole(argv []string, dir string, env []string, cols, rows uint16) (console, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, err
	}
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		closeHandles(inR, inW)
		return nil, err
	}
	var hpc windows.Handle
	if err := windows.CreatePseudoConsole(coord(cols, rows), inR, outW, 0, &hpc); err != nil {
		closeHandles(inR, inW, outR, outW)
		return nil, fmt.Errorf("the Windows console (ConPTY) did not open: %w", err)
	}
	closeHandles(inR, outW)
	process, err := spawnAttached(hpc, path, argv, dir, env)
	if err != nil {
		closeHandles(inW, outR)
		windows.ClosePseudoConsole(hpc)
		return nil, err
	}
	c := &conPTY{hpc: hpc, process: process, in: os.NewFile(uintptr(inW), "conpty-in"), out: os.NewFile(uintptr(outR), "conpty-out"), done: make(chan struct{})}
	go c.watch()
	return c, nil
}

func spawnAttached(hpc windows.Handle, path string, argv []string, dir string, env []string) (windows.Handle, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, err
	}
	defer attrs.Delete()
	ok, _, err := updateAttribute.Call(uintptr(unsafe.Pointer(attrs.List())), 0, windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, uintptr(hpc), unsafe.Sizeof(hpc), 0, 0)
	if ok == 0 {
		return 0, err
	}
	si := new(windows.StartupInfoEx)
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.ProcThreadAttributeList = attrs.List()
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv))
	if err != nil {
		return 0, err
	}
	folder, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	block, err := envBlock(env)
	if err != nil {
		return 0, err
	}
	pi := new(windows.ProcessInformation)
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcess(app, line, nil, nil, false, flags, block, folder, &si.StartupInfo, pi); err != nil {
		return 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

func envBlock(env []string) (*uint16, error) {
	if env == nil {
		return nil, nil
	}
	root := false
	for _, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), "SYSTEMROOT=") {
			root = true
		}
	}
	if !root {
		if v, ok := os.LookupEnv("SYSTEMROOT"); ok {
			env = append(env[:len(env):len(env)], "SYSTEMROOT="+v)
		}
	}
	block := []uint16{}
	for _, kv := range env {
		if strings.IndexByte(kv, 0) >= 0 {
			return nil, fmt.Errorf("an environment variable holds a NUL character")
		}
		block = append(block, utf16.Encode([]rune(kv))...)
		block = append(block, 0)
	}
	if len(block) == 0 {
		block = append(block, 0)
	}
	block = append(block, 0)
	return &block[0], nil
}

func (c *conPTY) watch() {
	_, _ = windows.WaitForSingleObject(c.process, windows.INFINITE)
	c.mu.Lock()
	_ = windows.GetExitCodeProcess(c.process, &c.code)
	_ = windows.CloseHandle(c.process)
	c.exited = true
	c.mu.Unlock()
	c.release()
	close(c.done)
}

func (c *conPTY) release() {
	c.mu.Lock()
	hpc := c.hpc
	c.hpc = 0
	c.mu.Unlock()
	if hpc != 0 {
		windows.ClosePseudoConsole(hpc)
	}
}

func (c *conPTY) Read(p []byte) (int, error) { return c.out.Read(p) }

func (c *conPTY) Write(p []byte) (int, error) { return c.in.Write(p) }

func (c *conPTY) Resize(cols, rows uint16) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hpc == 0 {
		return nil
	}
	return windows.ResizePseudoConsole(c.hpc, coord(cols, rows))
}

func (c *conPTY) Wait() error {
	<-c.done
	if c.code != 0 {
		return fmt.Errorf("exit status %d", c.code)
	}
	return nil
}

func (c *conPTY) Kill() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.exited {
		return nil
	}
	return windows.TerminateProcess(c.process, 1)
}

func (c *conPTY) Close() error {
	_ = c.in.Close()
	err := c.out.Close()
	c.release()
	return err
}
