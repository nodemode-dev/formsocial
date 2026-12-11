package agentlookup

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	BatchEndings = []string{".cmd", ".bat"}
	Runners      = []string{"node", "bun"}
)

const (
	dp0      = `"%(?:~dp0|dp0%)\\?([^"%\r\n]+?\.%s)"`
	runnerRe = `(?:"%_prog%"|(node|bun)(?:\.exe)?|"%(?:~dp0|dp0%)\\?(node|bun)\.exe")`
)

var (
	streamTail = regexp.MustCompile(`(?i)(?:::\$data)?[ .]*$`)
	shimScript = regexp.MustCompile(`(?im)(?:^|&)[ \t]*@?` + runnerRe + `[ \t]+` + strings.Replace(dp0, "%s", "(?:js|cjs|mjs)", 1) + `[ \t]+%\*[ \t\r]*$`)
	shimExe    = regexp.MustCompile(`(?im)(?:^|&)[ \t]*@?` + strings.Replace(dp0, "%s", "exe", 1) + `[ \t]+%\*[ \t\r]*$`)
	shimSets   = regexp.MustCompile(`(?i)\bset[ \t]+"?([A-Za-z_]\w*)=`)
	shimProg   = regexp.MustCompile(`(?i)\bset[ \t]+"?_prog=([^"\r\n]*)`)
	progValue  = regexp.MustCompile(`(?i)^(?:%(?:~dp0|dp0%)\\?)?(node|bun)(?:\.exe)?$`)
	cmdRefused = regexp.MustCompile("[&|<>^()!%\"\\x00-\\x1f\\x7f]")
	cmdQuoted  = regexp.MustCompile(`[ \t]`)
	shimOwn    = map[string]bool{"dp0": true, "_prog": true, "pathext": true, "node_path": true}
)

const Refusal = "Windows starts this program through the command interpreter (cmd.exe), which would change or act on the text, so it " +
	"was not started. Pass long or special text through standard input or a file if the program supports it, or point " +
	"the setting at the program's .exe or node script so it starts without the command interpreter."

type RefusedError struct{ Message string }

func (e *RefusedError) Error() string { return e.Message }

func Refused(err error) bool {
	var r *RefusedError
	return errors.As(err, &r)
}

func fileName(path string) string {
	path = strings.ReplaceAll(path, `\`, "/")
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	return path
}

func PlainName(path string) string {
	return strings.ToLower(streamTail.ReplaceAllString(fileName(path), ""))
}

func BatchFile(path string) bool {
	name := PlainName(path)
	for _, ending := range BatchEndings {
		if strings.HasSuffix(name, ending) {
			return true
		}
	}
	return false
}

func beside(folder, rel string) string {
	parts := []string{folder}
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		parts = append(parts, part)
	}
	return filepath.Join(parts...)
}

func shimRunner(text string, named []string) string {
	stems := map[string]bool{}
	bare := false
	for _, word := range named {
		if word == "" {
			bare = true
			continue
		}
		stems[strings.ToLower(word)] = true
	}
	if bare {
		for _, m := range shimProg.FindAllStringSubmatch(text, -1) {
			hit := progValue.FindStringSubmatch(strings.TrimSpace(m[1]))
			if hit == nil {
				return ""
			}
			stems[strings.ToLower(hit[1])] = true
		}
	}
	if len(stems) != 1 {
		return ""
	}
	for stem := range stems {
		return stem
	}
	return ""
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

func ShimTarget(shim string, env []string) []string {
	env = environ(env)
	folder := filepath.Dir(shim)
	f, err := os.Open(shim)
	if err != nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, 65536))
	f.Close()
	if err != nil {
		return nil
	}
	text := strings.ToValidUTF8(string(raw), "�")
	for _, m := range shimSets.FindAllStringSubmatch(text, -1) {
		if !shimOwn[strings.ToLower(m[1])] {
			return nil
		}
	}
	lines := shimScript.FindAllStringSubmatch(text, -1)
	scripts, named := []string{}, []string{}
	for _, m := range lines {
		scripts = append(scripts, beside(folder, m[3]))
		named = append(named, or(m[1], m[2]))
	}
	exes := []string{}
	for _, m := range shimExe.FindAllStringSubmatch(text, -1) {
		exes = append(exes, beside(folder, m[1]))
	}
	if len(scripts) > 0 && len(exes) == 0 && len(unique(scripts)) == 1 && isFile(scripts[0]) {
		runner := shimRunner(text, named)
		if runner == "" {
			return nil
		}
		found := filepath.Join(folder, runner+".exe")
		if !isFile(found) {
			found = which(runner, get(env, "PATH"), "windows")
		}
		if found == "" {
			return nil
		}
		return []string{found, scripts[0]}
	}
	if len(exes) > 0 && len(scripts) == 0 && len(unique(exes)) == 1 && isFile(exes[0]) {
		if name := PlainName(exes[0]); name != "node.exe" && name != "bun.exe" {
			return []string{exes[0]}
		}
	}
	return nil
}

func CmdSafe(words []string) error {
	for i, word := range words {
		if cmdRefused.MatchString(word) {
			what := "A word for this program"
			if i == 0 {
				what = "The path of this program"
			}
			return &RefusedError{what + ` has one of & | < > ^ ( ) ! % " or a control character. ` + Refusal}
		}
	}
	if len(words) == 0 || !cmdQuoted.MatchString(words[0]) {
		return nil
	}
	clash := strings.Contains(words[0], "@")
	for _, word := range words[1:] {
		if word == "" || cmdQuoted.MatchString(word) {
			clash = true
		}
	}
	if clash {
		return &RefusedError{"The path of this program has a space, and the command interpreter would drop its quotes when an " +
			"@ is in it or another word has a space or is empty. " + Refusal}
	}
	return nil
}

func ShortName(path string) string {
	short := shortName(path)
	if short == "" || cmdQuoted.MatchString(short) {
		return path
	}
	return short
}

func windowsArgv(words, env []string) ([]string, error) {
	if !BatchFile(words[0]) {
		return words, nil
	}
	if direct := ShimTarget(words[0], env); len(direct) > 0 && !BatchFile(direct[0]) {
		return append(direct, words[1:]...), nil
	}
	if err := CmdSafe(words); err != nil {
		shorter := make([]string, len(words))
		changed := false
		for i, w := range words {
			shorter[i] = w
			if cmdQuoted.MatchString(w) {
				shorter[i] = ShortName(w)
				changed = changed || shorter[i] != w
			}
		}
		if !changed {
			return nil, err
		}
		if err := CmdSafe(shorter); err != nil {
			return nil, err
		}
		words = shorter
	}
	return append([]string{or(get(env, "COMSPEC"), "cmd.exe"), "/c"}, words...), nil
}
