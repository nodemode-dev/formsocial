package agentlookup

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var appImageVars = []string{"APPDIR", "APPIMAGE", "ARGV0", "OWD", "APPIMAGE_UUID"}

func OutsideEnv(base []string) []string {
	base = environ(base)
	drop := map[string]bool{}
	put := []string{}
	for _, name := range libraryVars {
		if has(base, name+"_ORIG") {
			drop[name] = true
			put = append(put, name+"="+get(base, name+"_ORIG"))
		} else if has(base, "_MEIPASS2") {
			drop[name] = true
		}
	}
	out := append(without(base, drop), put...)
	if appdir := strings.TrimRight(get(base, "APPDIR"), "/"); appdir != "" {
		return leaveBundle(out, appdir)
	}
	return out
}

func ShellEnv(base []string) []string {
	env := OutsideEnv(base)
	marks := map[string]bool{}
	for _, name := range libraryVars {
		marks[name+"_ORIG"] = true
	}
	if get(env, "APPDIR") != "" {
		for _, name := range appImageVars {
			marks[name] = true
		}
	}
	return without(env, marks)
}

func without(env []string, names map[string]bool) []string {
	out := []string{}
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); !names[k] {
			out = append(out, kv)
		}
	}
	return out
}

func leaveBundle(env []string, appdir string) []string {
	inside := func(p string) bool { return p == appdir || strings.HasPrefix(p, appdir+"/") }
	outside := func(parts []string) []string {
		rest := []string{}
		for _, p := range parts {
			if p != "" && !inside(p) {
				rest = append(rest, p)
			}
		}
		return rest
	}
	out := []string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if k == "LD_PRELOAD" {
			kept := []string{}
			for _, p := range outside(strings.FieldsFunc(v, func(r rune) bool { return r == ':' || r == ' ' })) {
				if !strings.HasPrefix(filepath.Base(p), "libwayland-") {
					kept = append(kept, p)
				}
			}
			if len(kept) > 0 {
				out = append(out, k+"="+strings.Join(kept, ":"))
			}
			continue
		}
		parts := strings.Split(v, ":")
		if k == "APPDIR" || k == "PWD" || !slices.ContainsFunc(parts, inside) {
			out = append(out, kv)
			continue
		}
		if k == "PATH" || k == "XDG_DATA_DIRS" || slices.Contains(libraryVars, k) {
			if rest := outside(parts); len(rest) > 0 {
				out = append(out, k+"="+strings.Join(rest, ":"))
			}
		}
	}
	return out
}

func ChildEnv(c Child) []string {
	base := environ(c.Base)
	keep := c.Keep
	if keep == nil {
		keep = KeepEnv
	}
	outer := OutsideEnv(base)
	out := []string{}
	for _, kv := range outer {
		k, _, _ := strings.Cut(kv, "=")
		if k == "PATH" || (strings.HasPrefix(k, "CLAUDE") && !keep[k]) {
			continue
		}
		out = append(out, kv)
	}
	dirs, _ := ShellPath(base, c.ShellTimeout, false, c.Platform)
	parts := []string{}
	if c.Path != "" {
		parts = append(parts, filepath.Dir(c.Path))
	}
	parts = append(parts, c.Front...)
	parts = append(parts, dirs...)
	for _, program := range Order {
		for _, f := range Folders(program, c.Home, base, c.Platform) {
			if st, err := os.Stat(f); err == nil && st.IsDir() {
				parts = append(parts, f)
			}
		}
	}
	parts = append(parts, filepath.SplitList(get(outer, "PATH"))...)
	clean := []string{}
	for _, p := range unique(parts) {
		if p != "" {
			clean = append(clean, p)
		}
	}
	out = append(out, "PATH="+strings.Join(clean, string(os.PathListSeparator)))
	return append(out, c.Extra...)
}

var plain = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func quote(word string, fish bool) string {
	if plain.MatchString(word) {
		return word
	}
	if fish {
		return "'" + strings.ReplaceAll(strings.ReplaceAll(word, `\`, `\\`), "'", `\'`) + "'"
	}
	return "'" + strings.ReplaceAll(word, "'", `'"'"'`) + "'"
}

func StartArgv(cmd []string, env []string, platform string) ([]string, error) {
	env = environ(env)
	if Windows(platform) {
		return windowsArgv(append([]string{}, cmd...), env)
	}
	sh := LoginShell(env, platform)
	fish := filepath.Base(sh) == "fish"
	words := make([]string, len(cmd))
	for i, w := range cmd {
		words[i] = quote(w, fish)
	}
	return []string{sh, "-l", "-c", "exec " + strings.Join(words, " ")}, nil
}

type Result struct {
	Code   int
	Stdout string
	Stderr string
}

var ErrTimeout = errors.New("no answer in time")

func Run(cmd []string, env []string, timeout time.Duration, platform string) (Result, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	argv, err := StartArgv(cmd, env, platform)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	c.Env = env
	var stdout, stderr strings.Builder
	c.Stdout, c.Stderr = &stdout, &stderr
	c.WaitDelay = 2 * time.Second
	err = c.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	if ctx.Err() != nil {
		return res, ErrTimeout
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		res.Code = exit.ExitCode()
		return res, nil
	}
	return res, err
}

func lastLine(text string) string {
	last := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.Contains(line, envHint) {
			last = line
		}
	}
	if r := []rune(last); len(r) > 300 {
		last = string(r[:300])
	}
	return last
}

func version(text string) string {
	words := strings.Fields(text)
	for _, w := range words {
		if strings.ContainsAny(w, "0123456789") {
			return w
		}
	}
	if len(words) > 0 {
		return words[0]
	}
	return ""
}

func stamp(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return path + "|0|0"
	}
	return path + "|" + strconv.FormatInt(st.ModTime().UnixNano(), 10) + "|" + strconv.FormatInt(st.Size(), 10)
}

func Check(found Found, env []string, timeout time.Duration, fresh bool, platform string) Found {
	if found.Path == "" || found.How == "http" {
		return found
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	key := stamp(found.Path)
	lock.Lock()
	had, ok := checked[key]
	lock.Unlock()
	if fresh || (ok && had.state != "runs" && time.Since(had.at) >= retry) {
		ok = false
	}
	if !ok {
		if env == nil {
			env = ChildEnv(Child{Path: found.Path, Platform: platform})
		}
		res, err := Run([]string{found.Path, "--version"}, env, timeout, platform)
		had = kept{state: "broken", at: time.Now()}
		switch {
		case errors.Is(err, ErrTimeout):
			had.err = "it gave no answer to --version in " + seconds(timeout) + " seconds"
		case err != nil:
			had.err = err.Error()
			var pathErr *os.PathError
			if errors.As(err, &pathErr) {
				had.err = pathErr.Err.Error()
			}
		case res.Code == 0:
			had.state, had.version = "runs", version(res.Stdout)
		default:
			had.err = or(or(lastLine(res.Stderr), lastLine(res.Stdout)), "it ended with code "+strconv.Itoa(res.Code))
		}
		lock.Lock()
		checked[key] = had
		lock.Unlock()
	}
	found.State, found.Version, found.Error = had.state, had.version, had.err
	return found
}

func Sentence(found Found, install, otherwise string) string {
	if found.State == "missing" {
		ways := []string{}
		if install != "" {
			ways = append(ways, "install it with: "+install)
		}
		if otherwise != "" {
			ways = append(ways, otherwise)
		}
		tail := ""
		if len(ways) > 0 {
			joined := strings.Join(ways, ", or ") + "."
			tail = " " + strings.ToUpper(joined[:1]) + joined[1:]
		}
		return found.Title + " was not found. Looked in: " + strings.Join(found.Looked, "; ") + "." + tail
	}
	where := found.Path + " (" + or(how[found.How], found.How) + ")"
	if found.State == "broken" {
		tail := ""
		if otherwise != "" {
			tail = " To use another copy, " + otherwise + "."
		}
		return found.Title + " was found at " + where + " but does not start: " + found.Error + "." + tail
	}
	return found.Title + " is at " + where + "."
}

func Answer(found Found, install, otherwise string) Status {
	out := Status{Installed: found.State == "runs", Finding: found.State, How: found.How, Looked: append([]string{}, found.Looked...), Error: found.Error,
		Said: Sentence(found, install, otherwise)}
	if found.Path != "" {
		p := found.Path
		out.Path = &p
	}
	if found.Version != "" {
		v := found.Version
		out.Version = &v
	}
	return out
}
