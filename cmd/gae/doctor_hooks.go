package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Doctor reads hook settings; it cannot tell whether an agent loaded or trusted them, or what a hook
// would decide. It reports configuration and says that enforcement was not verified.

type hookSettings struct {
	Hooks struct {
		PreToolUse []struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"PreToolUse"`
	} `json:"hooks"`
}

func reportHooks(root string) {
	reportHook(root, "Claude Code", "claude-code", ".claude/settings.json", ".claude/settings.local.json")
	reportHook(root, "Codex", "codex", ".codex/hooks.json")
	fmt.Println("  note enforcement not verified: hooks are a soft control (GAE ADR 0003) and no tool call was exercised.")
	fmt.Println("       Check in a live session that the agent loaded them (Codex: trusted via /hooks).")
}

func reportHook(root, name, agent string, files ...string) {
	gaeHook := regexp.MustCompile(`\shook\s+` + agent + `(\s|$)`)
	warn := func(format string, args ...any) { fmt.Printf("  warn "+format+"\n", args...) }
	found := false
	for _, file := range files {
		b, err := os.ReadFile(filepath.Join(root, file))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var s hookSettings
		if err != nil || json.Unmarshal(b, &s) != nil {
			warn("%s hook: cannot read %s", name, file)
			continue
		}
		for _, group := range s.Hooks.PreToolUse {
			for _, h := range group.Hooks {
				if !gaeHook.MatchString(h.Command) {
					continue
				}
				found = true
				program, checked := hookProgram(root, h.Command)
				switch {
				case !checked:
					warn("%s hook configured in %s, but its command was not checked (it uses a shell variable)", name, file)
				case !runnable(root, program):
					warn("%s hook command cannot run: %q not found or not executable; tool calls may run unchecked", name, program)
				case group.Matcher != "" && group.Matcher != "*":
					warn("%s hook configured in %s for matcher %q only", name, file, group.Matcher)
				default:
					fmt.Printf("  ok   %s hook configured in %s\n", name, file)
				}
			}
		}
	}
	if !found {
		warn("%s hook not configured (gae agent configure %s)", name, agent)
	}
}

// hookProgram returns the first word of a hook command, undoing the quoting shellQuote applies.
func hookProgram(root, command string) (program string, checked bool) {
	command = strings.NewReplacer("${CLAUDE_PROJECT_DIR}", root, "$CLAUDE_PROJECT_DIR", root).Replace(command)
	var word strings.Builder
	var quote rune
	escaped := false
	for _, c := range strings.TrimSpace(command) {
		switch {
		case escaped:
			word.WriteRune(c)
			escaped = false
		case quote == '\'' && c != '\'':
			word.WriteRune(c)
		case c == quote:
			quote = 0
		case c == '$' || c == '`':
			return "", false
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote == 0 && c == '\\' && runtime.GOOS != "windows":
			escaped = true
		case quote == 0 && (c == ' ' || c == '\t'):
			return word.String(), true
		default:
			word.WriteRune(c)
		}
	}
	return word.String(), true
}

// runnable reports whether the program exists as the hook would find it from the repository root.
func runnable(root, program string) bool {
	if !strings.ContainsAny(program, `/\`) {
		_, err := exec.LookPath(program)
		return err == nil
	}
	if !filepath.IsAbs(program) {
		program = filepath.Join(root, program)
	}
	info, err := os.Stat(program)
	return err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0)
}
