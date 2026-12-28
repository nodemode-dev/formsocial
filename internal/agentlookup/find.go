package agentlookup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func which(name, path, platform string) string {
	endings := []string{""}
	if Windows(platform) {
		endings = append([]string{""}, windowsEndings...)
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		for _, ending := range endings {
			if p := filepath.Join(dir, name+ending); Runnable(p, platform) {
				return p
			}
		}
	}
	return ""
}

func onPath(program, path, platform string) string {
	if path == "" {
		return ""
	}
	for _, name := range Programs[program].Names {
		if hit := which(name, path, platform); hit != "" && trusted(program, hit) {
			if abs, err := filepath.Abs(hit); err == nil {
				return abs
			}
			return hit
		}
	}
	return ""
}

func LoginShell(env []string, platform string) string {
	env = environ(env)
	if chosen := get(env, "SHELL"); chosen != "" {
		return chosen
	}
	if system(platform) == "darwin" {
		if _, err := os.Stat("/bin/zsh"); err == nil {
			return "/bin/zsh"
		}
	}
	if p, err := exec.LookPath("bash"); err == nil {
		return p
	}
	return "/bin/sh"
}

func seconds(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'g', -1, 64) }

func askShell(sh string, flags []string, env []string, timeout time.Duration) []string {
	script := `printf "%s%s%s" ` + mark + ` "$PATH" ` + mark
	if filepath.Base(sh) == "fish" {
		script = "printf '%s%s%s' " + mark + " (string join : $PATH) " + mark
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, sh, append(append([]string{}, flags...), "-c", script)...)
	cmd.Env = env
	ownSession(cmd)
	cmd.WaitDelay = 2 * time.Second
	out, _ := cmd.Output()
	if ctx.Err() != nil {
		return nil
	}
	text := string(out)
	start := strings.Index(text, mark)
	if start < 0 {
		return nil
	}
	rest := text[start+len(mark):]
	end := strings.Index(rest, mark)
	if end < 0 {
		return nil
	}
	parts := []string{}
	for _, p := range filepath.SplitList(rest[:end]) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return parts
}

func ShellPath(env []string, timeout time.Duration, fresh bool, platform string) ([]string, string) {
	env = ShellEnv(env)
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	lock.Lock()
	defer lock.Unlock()
	if shell.set && !fresh && (len(shell.path) > 0 || time.Since(shell.at) < retry) {
		return append([]string{}, shell.path...), shell.note
	}
	var path []string
	note := ""
	if Windows(platform) {
		path = registryPath()
		note = "the Path values in the registry"
		if len(path) == 0 {
			note = "the Path values in the registry (none could be read)"
		}
	} else {
		sh := LoginShell(env, platform)
		name := filepath.Base(sh)
		path = askShell(sh, []string{"-l", "-i"}, env, timeout)
		note = "your shell (" + name + ", login and interactive)"
		if path == nil {
			path = askShell(sh, []string{"-l"}, env, timeout)
			note = "your shell (" + name + ", login only: the interactive start gave no PATH within " + seconds(timeout) + " s)"
		}
		if path == nil {
			note = "your shell (" + name + " gave no PATH within " + seconds(timeout) + " s)"
		}
	}
	shell.set, shell.path, shell.note, shell.at = true, append([]string{}, path...), note, time.Now()
	return append([]string{}, path...), note
}

func Find(program string, q Query) Found {
	env := environ(q.Env)
	platform := system(q.Platform)
	spec := Programs[program]
	found := Found{Program: program, Title: spec.Title, State: "missing", Looked: []string{}}
	at := func(path, by string) Found {
		found.Path, found.How, found.State = path, by, "found"
		return found
	}
	if q.Setting != nil {
		chosen := strings.TrimSpace(*q.Setting)
		if chosen != "" && Runnable(chosen, platform) {
			return at(expand(chosen), "setting")
		}
		if chosen != "" {
			found.Looked = append(found.Looked, "your setting ("+chosen+", which is not a program that can run)")
		} else {
			found.Looked = append(found.Looked, "your setting (empty)")
		}
	}
	for _, name := range q.OverrideVars {
		value := strings.TrimSpace(get(env, name))
		if value != "" && Runnable(value, platform) {
			return at(expand(value), "override")
		}
		if value != "" {
			found.Looked = append(found.Looked, name+" ("+value+", which is not a program that can run)")
		}
	}
	if len(spec.Names) == 0 {
		return found
	}
	enginePath := get(env, "PATH")
	if hit := onPath(program, enginePath, platform); hit != "" {
		return at(hit, "path")
	}
	found.Looked = append(found.Looked, "PATH ("+or(enginePath, "empty")+")")
	places := Candidates(program, q.Home, env, platform)
	for _, place := range places {
		if Runnable(place, platform) && trusted(program, place) {
			return at(place, "folder")
		}
	}
	shown := []string{}
	for _, place := range places {
		shown = append(shown, Short(filepath.Dir(place), q.Home))
	}
	found.Looked = append(found.Looked, strings.Join(unique(shown), ", "))
	dirs, note := ShellPath(env, q.ShellTimeout, q.Fresh, platform)
	if hit := onPath(program, strings.Join(dirs, string(os.PathListSeparator)), platform); hit != "" {
		return at(hit, "shell")
	}
	found.Looked = append(found.Looked, note)
	return found
}
