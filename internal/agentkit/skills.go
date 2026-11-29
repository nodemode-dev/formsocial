package agentkit

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
)

var SkillHomes = []string{".claude", ".agents"}

type SkillsReport struct {
	Folders []string `json:"folders"`
	Written []string `json:"written"`
	Same    int      `json:"same"`
	Kept    []string `json:"kept"`
}

func WriteSkills(pack fs.FS, dest string, replace, dryRun bool) (SkillsReport, error) {
	rep := SkillsReport{Folders: []string{}, Written: []string{}, Kept: []string{}}
	for _, home := range SkillHomes {
		root := filepath.Join(dest, home, "skills", SkillName)
		rep.Folders = append(rep.Folders, root)
		err := fs.WalkDir(pack, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			want, err := fs.ReadFile(pack, p)
			if err != nil {
				return err
			}
			target := filepath.Join(root, filepath.FromSlash(p))
			have, existed, err := readIfExists(target)
			if err != nil {
				return err
			}
			if existed && bytes.Equal(have, want) {
				rep.Same++
				return nil
			}
			if existed && !replace {
				rep.Kept = append(rep.Kept, target)
				return nil
			}
			rep.Written = append(rep.Written, target)
			if dryRun {
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			return os.WriteFile(target, want, 0o644)
		})
		if err != nil {
			return rep, err
		}
	}
	return rep, nil
}
