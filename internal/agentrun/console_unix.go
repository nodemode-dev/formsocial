//go:build !windows

package agentrun

import (
	"os"
	"os/exec"

	"github.com/creack/pty"
)

type ptyConsole struct {
	f   *os.File
	cmd *exec.Cmd
}

func startConsole(argv []string, dir string, env []string, cols, rows uint16) (console, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, err
	}
	return &ptyConsole{f: f, cmd: cmd}, nil
}

func (c *ptyConsole) Read(p []byte) (int, error) { return c.f.Read(p) }

func (c *ptyConsole) Write(p []byte) (int, error) { return c.f.Write(p) }

func (c *ptyConsole) Resize(cols, rows uint16) error {
	return pty.Setsize(c.f, &pty.Winsize{Cols: cols, Rows: rows})
}

func (c *ptyConsole) Wait() error { return c.cmd.Wait() }

func (c *ptyConsole) Kill() error {
	if c.cmd.Process == nil {
		return nil
	}
	return c.cmd.Process.Kill()
}

func (c *ptyConsole) Close() error { return c.f.Close() }
