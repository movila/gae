package normalize

import (
	"regexp"
	"slices"
	"strings"
)

// Splitting on separators inside quotes reads text as commands, but it is also what catches
// `bash -c "x; terraform apply"`. So quotes are honoured only when the whole line can be parsed with
// certainty AND every command in it treats its arguments as data. Everything else is judged by the
// plain split, as before.

// simpleCommand is one command of a line that parseSimple understood completely.
type simpleCommand struct {
	text  string   // as written
	words []string // after quote removal
}

// parseSimple splits a line on `;`, `&&`, `||`, `|` and newlines outside quotes. ok is false for
// anything it does not model: expansion, substitution, escapes, comments, globs, grouping, background
// jobs, unterminated quotes, and any redirection other than `2>/dev/null` and `2>&1`.
func parseSimple(line string) (cmds []simpleCommand, ok bool) {
	var (
		words  []string
		word   strings.Builder
		inWord bool
		quote  byte
		start  int
	)
	endWord := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	endCommand := func(end, next int) {
		endWord()
		if len(words) > 0 {
			cmds = append(cmds, simpleCommand{text: strings.TrimSpace(line[start:end]), words: words})
			words = nil
		}
		start = next
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c < ' ' && c != '\n' && c != '\t' || c == 0x7f {
			return nil, false
		}
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case quote == '"':
			switch c {
			case '"':
				quote = 0
			case '$', '`', '\\':
				return nil, false
			default:
				word.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, inWord = c, true
		case c == ' ' || c == '\t':
			endWord()
		case c == ';' || c == '\n':
			endCommand(i, i+1)
		case c == '|' || c == '&':
			double := i+1 < len(line) && line[i+1] == c
			if c == '&' && !double {
				return nil, false // a background job
			}
			endCommand(i, i+1)
			if double {
				start++
				i++
			}
		case c == '2' && !inWord && harmlessRedirect(line[i:]) != "":
			i += len(harmlessRedirect(line[i:])) - 1
		case strings.IndexByte("$`\\#<>(){}*?[", c) >= 0:
			return nil, false
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	endCommand(len(line), len(line))
	return cmds, true
}

// harmlessRedirect returns the redirection at the start of s if it only discards or merges errors.
func harmlessRedirect(s string) string {
	for _, r := range []string{"2>/dev/null", "2>&1"} {
		if rest, found := strings.CutPrefix(s, r); found && (rest == "" || strings.IndexByte(" \t\n;|&", rest[0]) >= 0) {
			return r
		}
	}
	return ""
}

// Flags of the Git read commands that neither write a file nor run a program. This is an allowlist
// because Git accepts abbreviated long options, so `--outp=x` writes a file just as `--output=x` does.
var gitReadFlag = regexp.MustCompile(`^(--|--oneline|--short|--stat|--name-only|--name-status|--cached|--staged|` +
	`-p|--patch|--porcelain|--no-color|--follow|--graph|--all|-n|-[0-9]+|-U[0-9]+|` +
	`--(format|pretty|since|author)=.*)$`)

// reader reports whether a command only reads. Names must be bare: a path or a leading assignment
// could run something else.
func reader(words []string) bool {
	switch words[0] {
	case "cat", "head", "tail", "wc", "grep", "ls":
		return true
	case "git":
		if len(words) < 2 || !slices.Contains([]string{"diff", "log", "show", "blame", "status"}, words[1]) {
			return false
		}
		for _, w := range words[2:] {
			if strings.HasPrefix(w, "-") && !gitReadFlag.MatchString(w) {
				return false
			}
		}
		return true
	}
	return false
}

// takesData reports whether a command never executes its arguments.
func takesData(words []string) bool {
	switch words[0] {
	case "echo", "printf", "cd":
		return true
	case "git":
		if len(words) > 1 && words[1] == "commit" {
			return true
		}
	}
	return reader(words)
}

// dataOnly returns the commands of a line whose quoting can be honoured.
func dataOnly(line string) ([]simpleCommand, bool) {
	cmds, ok := parseSimple(line)
	if !ok || len(cmds) == 0 {
		return nil, false
	}
	for _, c := range cmds {
		if !takesData(c.words) {
			return nil, false
		}
	}
	return cmds, true
}

// readsOnly reports whether every command in the line reads, changes directory or prints.
func readsOnly(cmds []simpleCommand) bool {
	for _, c := range cmds {
		if w := c.words[0]; w != "cd" && w != "echo" && !reader(c.words) {
			return false
		}
	}
	return true
}
