package formsocial

import (
	"embed"
	"io/fs"
)

//go:embed all:web/dist
var dist embed.FS

//go:embed NOTICE
var notice string

//go:embed all:.claude/skills/formsocial-harness
var skills embed.FS

func Skills() fs.FS {
	sub, err := fs.Sub(skills, ".claude/skills/formsocial-harness")
	if err != nil {
		panic(err)
	}
	return sub
}

func Dist() fs.FS {
	sub, err := fs.Sub(dist, "web/dist")
	if err != nil {
		panic(err)
	}
	return sub
}

func Notice() string {
	return notice
}
