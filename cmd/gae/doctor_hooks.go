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
	// Matching text finds the entries worth looking at; it does not show that they run GAE.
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
				program, args, checked := hookProgram(root, h.Command)
				switch {
				case !checked:
					warn("%s hook configured in %s, but its command was not checked (it uses a shell variable)", name, file)
				case !runnable(root, program):
					warn("%s hook command cannot run: %q not found or not executable; tool calls may run unchecked", name, program)
				case !sameAsThisBinary(root, program):
					warn("%s hook in %s runs %q, which is not this gae binary; not verified", name, file, program)
				case !hookArgs(agent).MatchString(args):
					warn("%s hook in %s adds arguments or shell syntax that doctor does not check", name, file)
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

// hookArgs matches what `gae agent configure` writes after the program, and nothing else.
func hookArgs(agent string) *regexp.Regexp {
	return regexp.MustCompile(`^hook ` + agent + `( --defer-approval)?$`)
}

// hookProgram splits a hook command into its first word, undoing the quoting shellQuote applies, and
// the rest of the line.
func hookProgram(root, command string) (program, args string, checked bool) {
	command = strings.NewReplacer("${CLAUDE_PROJECT_DIR}", root, "$CLAUDE_PROJECT_DIR", root).Replace(command)
	var word strings.Builder
	var quote rune
	escaped := false
	command = strings.TrimSpace(command)
	for i, c := range command {
		switch {
		case escaped:
			word.WriteRune(c)
			escaped = false
		case quote == '\'' && c != '\'':
			word.WriteRune(c)
		case c == quote:
			quote = 0
		case c == '$' || c == '`':
			return "", "", false
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote == 0 && c == '\\' && runtime.GOOS != "windows":
			escaped = true
		case quote == 0 && (c == ' ' || c == '\t'):
			return word.String(), strings.TrimSpace(command[i:]), true
		default:
			word.WriteRune(c)
		}
	}
	return word.String(), "", true
}

// sameAsThisBinary reports whether the hook runs the gae that is assessing it. That is the only program
// doctor can vouch for: a name or a matching argument list proves nothing about what a file does.
func sameAsThisBinary(root, program string) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	if !strings.ContainsAny(program, `/\`) {
		if program, err = exec.LookPath(program); err != nil {
			return false
		}
	} else if !filepath.IsAbs(program) {
		program = filepath.Join(root, program)
	}
	a, errA := os.Stat(self)
	b, errB := os.Stat(program)
	return errA == nil && errB == nil && os.SameFile(a, b)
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
