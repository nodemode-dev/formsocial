package agentkit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

func Install(ctx context.Context, opts InstallOptions) (Report, error) {
	o, err := defaults(opts)
	rep := Report{DryRun: o.DryRun, Results: []Result{}}
	if err != nil {
		return rep, fmt.Errorf("cannot find your home folder: %w", err)
	}
	where := places(o.Home, o.Getenv)
	for _, program := range o.Programs {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		p, ok := where[program]
		if !ok {
			rep.Results = append(rep.Results, Result{Program: program, Title: Title(program), Status: StatusFailed, Detail: "FormSocial does not know a program called " + program + "."})
			continue
		}
		rep.Results = append(rep.Results, one(program, p, o))
	}
	return rep, nil
}

func one(program string, p place, o InstallOptions) Result {
	r := Result{Program: program, Title: Title(program), Path: p.path}
	if !o.Force && !installed(p, o.LookPath) {
		r.Status = StatusNotInstalled
		r.Detail = r.Title + " was not found on this computer, so nothing was written."
		return r
	}
	before, existed, err := readIfExists(p.path)
	if err != nil {
		r.Status = StatusFailed
		r.Detail = "Could not read " + p.path + ": " + err.Error()
		return r
	}
	var after []byte
	if program == "codex" {
		after, r.Status = mergeTOML(before, codexBlock(o), o.Replace)
	} else {
		after, r.Status, err = mergeJSON(before, entryFor(program, o), o.Replace)
		if err != nil {
			r.Status = StatusFailed
			r.Detail = p.path + ": " + err.Error() + "."
			return r
		}
	}
	switch r.Status {
	case StatusUnchanged:
		r.Detail = r.Title + " already has the same formsocial entry."
		return r
	case StatusTaken:
		r.Detail = r.Title + " already has a different entry named formsocial. It was left alone. Run again with replace to overwrite it."
		return r
	}
	if o.DryRun {
		r.Detail = "Would " + verb(r.Status) + " the formsocial entry in " + p.path + "."
		if existed {
			r.Backup = p.path + BackupSuffix
		}
		return r
	}
	backup, err := write(p.path, before, existed, after)
	if err != nil {
		r.Status = StatusFailed
		r.Detail = "Could not write " + p.path + ": " + err.Error()
		return r
	}
	r.Written = true
	r.Backup = backup
	r.Detail = verbDone(r.Status) + " the formsocial entry in " + p.path + "."
	return r
}

func verb(status string) string {
	if status == StatusReplaced {
		return "replace"
	}
	return "add"
}

func verbDone(status string) string {
	if status == StatusReplaced {
		return "Replaced"
	}
	return "Added"
}

func write(path string, before []byte, existed bool, after []byte) (string, error) {
	mode := os.FileMode(0o600)
	backup := ""
	if existed {
		if st, err := os.Stat(path); err == nil {
			mode = st.Mode().Perm()
		}
		bak := path + BackupSuffix
		if _, err := os.Stat(bak); os.IsNotExist(err) {
			if err := os.WriteFile(bak, before, mode); err != nil {
				return "", err
			}
			backup = bak
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return backup, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".formsocial-*.tmp")
	if err != nil {
		return backup, err
	}
	name := tmp.Name()
	if _, err := tmp.Write(after); err != nil {
		tmp.Close()
		os.Remove(name)
		return backup, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return backup, err
	}
	if err := os.Chmod(name, mode); err != nil {
		os.Remove(name)
		return backup, err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return backup, err
	}
	return backup, nil
}
