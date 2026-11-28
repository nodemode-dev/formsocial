package agentkit

import (
	"regexp"
	"strings"
)

var headerRE = regexp.MustCompile(`^\s*\[\[?\s*([^\]]+?)\s*\]\]?\s*(#.*)?$`)

func codexBlock(o InstallOptions) string {
	return "[mcp_servers." + Server + "]\n" +
		"url = \"" + o.URL + "/mcp\"\n" +
		"bearer_token_env_var = \"" + TokenVar + "\"\n" +
		"startup_timeout_sec = 20\n" +
		"tool_timeout_sec = 180\n"
}

func ours(table string) bool {
	t := strings.ReplaceAll(table, `"`, "")
	t = strings.ReplaceAll(t, " ", "")
	return t == "mcp_servers."+Server || strings.HasPrefix(t, "mcp_servers."+Server+".")
}

func mergeTOML(before []byte, block string, replace bool) ([]byte, string) {
	text := string(before)
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	start, end := -1, -1
	inOurs := false
	for i, ln := range lines {
		m := headerRE.FindStringSubmatch(strings.TrimRight(ln, "\r\n"))
		if m == nil {
			continue
		}
		if ours(m[1]) {
			if start < 0 {
				start = i
			}
			inOurs = true
			end = len(lines)
			continue
		}
		if inOurs {
			end = i
			inOurs = false
			break
		}
	}
	if start < 0 {
		sep := ""
		if len(text) > 0 {
			if !strings.HasSuffix(text, "\n") {
				sep = "\n"
			}
			sep += "\n"
		}
		return []byte(text + sep + block), StatusAdded
	}
	have := strings.Join(lines[start:end], "")
	if strings.TrimSpace(have) == strings.TrimSpace(block) {
		return before, StatusUnchanged
	}
	if !replace {
		return before, StatusTaken
	}
	tail := strings.Join(lines[end:], "")
	head := strings.Join(lines[:start], "")
	if tail != "" {
		block += "\n"
	}
	return []byte(head + block + tail), StatusReplaced
}
