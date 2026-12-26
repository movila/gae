package taskcontract

import "strings"

type field struct {
	value string
	count int
}

func (f field) text() string {
	if f.count == 1 {
		return strings.TrimSpace(f.value)
	}
	return ""
}

var metadataKeys = []string{"Task driver", "Starting commit", "Write scope", "Dependencies", "Constraints"}

// parseBody recognizes the task handoff fields and the existing Markdown headings.
func parseBody(body string) (map[string]field, map[string]field) {
	metadata := make(map[string]field)
	sections := make(map[string]field)
	var section, fence string
	var sectionText strings.Builder
	inComment := false
	saveSection := func() {
		if section != "" {
			f := sections[section]
			f.count++
			f.value = sectionText.String()
			sections[section] = f
		}
		sectionText.Reset()
	}
	for raw := range strings.SplitSeq(body, "\n") {
		if fence != "" {
			marker, suffix := fenceMarker(raw)
			if len(marker) >= len(fence) && marker[0] == fence[0] && strings.TrimSpace(suffix) == "" {
				fence = ""
			}
			continue
		}
		line := uncomment(raw, &inComment)
		if marker, _ := fenceMarker(line); marker != "" {
			fence = marker
			continue
		}
		trimmed, isBlock := blockLine(line)
		if isBlock && (strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "# ")) {
			saveSection()
			section = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			continue
		}
		if isBlock && (section == "" || section == "Decisions" || section == "Handoff") {
			key, value, ok := strings.Cut(trimmed, ":")
			for _, allowed := range metadataKeys {
				if ok && strings.TrimSpace(key) == allowed {
					f := metadata[allowed]
					f.count++
					f.value = value
					metadata[allowed] = f
					break
				}
			}
		}
		sectionText.WriteString(line)
		sectionText.WriteByte('\n')
	}
	saveSection()
	return metadata, sections
}

// blockLine excludes indented code from heading, metadata and fence recognition.
func blockLine(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	return trimmed, len(line)-len(trimmed) <= 3 && !strings.HasPrefix(trimmed, "\t")
}

func fenceMarker(line string) (string, string) {
	trimmed, isBlock := blockLine(line)
	if !isBlock || trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return "", ""
	}
	i := 1
	for i < len(trimmed) && trimmed[i] == trimmed[0] {
		i++
	}
	if i < 3 {
		return "", ""
	}
	return trimmed[:i], trimmed[i:]
}

func uncomment(line string, inComment *bool) string {
	var visible strings.Builder
	for {
		if *inComment {
			_, rest, found := strings.Cut(line, "-->")
			if !found {
				return visible.String()
			}
			*inComment = false
			line = rest
		}
		before, rest, found := strings.Cut(line, "<!--")
		visible.WriteString(before)
		if !found {
			return visible.String()
		}
		*inComment = true
		line = rest
	}
}
