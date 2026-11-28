package agentlookup

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var digits = regexp.MustCompile(`\d+`)

func versionKey(name string) []int {
	out := []int{}
	for _, d := range digits.FindAllString(name, -1) {
		n, _ := strconv.Atoi(d)
		out = append(out, n)
	}
	if len(out) == 0 {
		return []int{0}
	}
	return out
}

func newer(a, b []int) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return len(a) > len(b)
}

func versions(base, tail string) []string {
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	names := []string{}
	for _, e := range entries {
		if st, err := os.Stat(filepath.Join(base, e.Name())); err == nil && st.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return newer(versionKey(names[i]), versionKey(names[j])) })
	out := []string{}
	for _, n := range names {
		out = append(out, filepath.Join(base, n, filepath.FromSlash(tail)))
	}
	return out
}

var SystemFolders = func(platform string) []string {
	platform = system(platform)
	if Windows(platform) {
		return nil
	}
	if platform == "darwin" {
		return []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
	}
	return []string{"/usr/local/bin", "/usr/bin", "/snap/bin", "/home/linuxbrew/.linuxbrew/bin"}
}

func Folders(program, home string, env []string, platform string) []string {
	platform, home, env = system(platform), homeOf(home), environ(env)
	win := Windows(platform)
	spec := Programs[program]
	if len(spec.Names) == 0 {
		return []string{}
	}
	out := []string{}
	for _, key := range []string{"NPM_CONFIG_PREFIX", "npm_config_prefix"} {
		if v := get(env, key); v != "" {
			if win {
				out = append(out, v)
			} else {
				out = append(out, filepath.Join(v, "bin"))
			}
		}
	}
	for _, pair := range [][2]string{{"PNPM_HOME", ""}, {"VOLTA_HOME", "bin"}, {"BUN_INSTALL", "bin"}, {"NVM_SYMLINK", ""}} {
		if v := get(env, pair[0]); v != "" {
			out = append(out, filepath.Join(v, pair[1]))
		}
	}
	if win {
		roots := map[string]string{"home": home, "roaming": or(get(env, "APPDATA"), filepath.Join(home, "AppData", "Roaming")), "local": or(get(env, "LOCALAPPDATA"), filepath.Join(home, "AppData", "Local"))}
		out = append(out, filepath.Join(home, ".local", "bin"), filepath.Join(roots["roaming"], "npm"), filepath.Join(roots["local"], "npm"), filepath.Join(roots["local"], "pnpm"),
			filepath.Join(roots["local"], "Volta", "bin"), filepath.Join(home, ".bun", "bin"), filepath.Join(home, ".volta", "bin"))
		for _, place := range spec.Windows {
			root, rest, _ := strings.Cut(place, ":")
			out = append(out, filepath.Join(roots[root], filepath.FromSlash(rest)))
		}
		return unique(out)
	}
	out = append(out, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".npm-global", "bin"), filepath.Join(home, ".bun", "bin"), filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".local", "share", "pnpm"))
	if platform == "darwin" {
		out = append(out, filepath.Join(home, "Library", "pnpm"))
	}
	out = append(out, versions(filepath.Join(home, ".nvm", "versions", "node"), "bin")...)
	out = append(out, versions(filepath.Join(home, ".local", "share", "fnm", "node-versions"), "installation/bin")...)
	out = append(out, versions(filepath.Join(home, "Library", "Application Support", "fnm", "node-versions"), "installation/bin")...)
	out = append(out, versions(filepath.Join(home, ".asdf", "installs", "nodejs"), "bin")...)
	out = append(out, versions(filepath.Join(home, ".local", "share", "mise", "installs", "node"), "bin")...)
	out = append(out, filepath.Join(home, ".asdf", "shims"), filepath.Join(home, ".local", "share", "mise", "shims"))
	for _, place := range spec.Home {
		base, tail, star := strings.Cut(place, "*")
		if star {
			out = append(out, versions(filepath.Join(home, filepath.FromSlash(strings.Trim(base, "/"))), strings.Trim(tail, "/"))...)
		} else {
			out = append(out, filepath.Join(home, filepath.FromSlash(place)))
		}
	}
	out = append(out, SystemFolders(platform)...)
	return unique(out)
}

func subfolders(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, e := range entries {
		if st, err := os.Stat(filepath.Join(root, e.Name())); err == nil && st.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func searched(root string, fragments []string) []string {
	named := func(name string) bool {
		for _, f := range fragments {
			if strings.Contains(strings.ToLower(name), f) {
				return true
			}
		}
		return false
	}
	out := []string{}
	for _, one := range subfolders(root) {
		if named(one) {
			out = append(out, filepath.Join(root, one))
		}
		for _, two := range subfolders(filepath.Join(root, one)) {
			if named(one) || named(two) {
				out = append(out, filepath.Join(root, one, two))
			}
		}
	}
	return out
}

func Candidates(program, home string, env []string, platform string) []string {
	platform, home, env = system(platform), homeOf(home), environ(env)
	spec := Programs[program]
	endings := []string{""}
	if Windows(platform) {
		endings = windowsEndings
	}
	places := Folders(program, home, env, platform)
	if Windows(platform) && len(spec.WindowsSearch) > 0 {
		places = append(places, searched(or(get(env, "LOCALAPPDATA"), filepath.Join(home, "AppData", "Local")), spec.WindowsSearch)...)
	}
	out := []string{}
	for _, folder := range unique(places) {
		for _, name := range spec.Names {
			for _, ending := range endings {
				out = append(out, filepath.Join(folder, name+ending))
			}
		}
	}
	if platform == "darwin" {
		for _, apps := range []string{"/Applications", filepath.Join(home, "Applications")} {
			for _, inside := range spec.MacFiles {
				out = append(out, filepath.Join(apps, filepath.FromSlash(inside)))
			}
		}
	}
	return out
}

func trusted(program, path string) bool {
	name := strings.ToLower(filepath.Base(path))
	stem := name
	for _, ending := range windowsEndings {
		if strings.HasSuffix(name, ending) {
			stem = name[:strings.LastIndex(name, ".")]
		}
	}
	word := Programs[program].Real[stem]
	if word == "" {
		return true
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return strings.Contains(strings.ToLower(abs), word)
}
