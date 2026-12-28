// Package normalize maps vendor-specific tool calls onto canonical GAE actions.
package normalize

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/movila/gae/internal/config"
)

type Body struct {
	Type      string   `json:"type"`
	Resource  string   `json:"resource,omitempty"`
	Operation string   `json:"operation,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Command   string   `json:"command,omitempty"`
	Ref       string   `json:"ref,omitempty"`
	Server    string   `json:"server,omitempty"`
	Tool      string   `json:"tool,omitempty"`
}

// Action is the canonical, agent-independent action document evaluated by policy.
type Action struct {
	SchemaVersion string `json:"schema_version"`
	Agent         struct {
		Type      string `json:"type"`
		SessionID string `json:"session_id,omitempty"`
	} `json:"agent"`
	Principal struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	} `json:"principal"`
	Task struct {
		ID string `json:"id"`
	} `json:"task"`
	Action      Body   `json:"action"`
	Environment string `json:"environment"`
	Execution   struct {
		Channel string `json:"channel"`
	} `json:"execution"`
}

// Runtime carries attributes established by the trusted runtime, not by the agent.
type Runtime struct {
	Config    *config.Config
	TaskID    string
	SessionID string
}

func (r Runtime) wrap(agent string, b Body) Action {
	var a Action
	a.SchemaVersion = "1.0"
	a.Agent.Type = agent
	a.Agent.SessionID = r.SessionID
	a.Principal.ID = r.Config.Spec.Runtime.Principal.ID
	a.Principal.Role = r.Config.Spec.Runtime.Principal.Role
	a.Task.ID = r.TaskID
	a.Environment = r.Config.Spec.Runtime.Environment
	a.Execution.Channel = "local-agent"
	a.Action = b
	return a
}

// HookInput is the subset of a PreToolUse hook payload shared by Claude Code and Codex.
type HookInput struct {
	SessionID string          `json:"session_id"`
	Cwd       string          `json:"cwd"`
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
	ToolUseID string          `json:"tool_use_id"`
	EventName string          `json:"hook_event_name"`
	TurnID    string          `json:"turn_id"`
	MCPServer *MCPServer      `json:"mcp_server"`
}

// MCPServer is what Claude Code reports about the server behind an MCP tool call (v2.1.274 or later).
type MCPServer struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	BuiltIn bool   `json:"built_in"`
}

// InputDigest identifies a tool call's input independent of hook event. A PermissionRequest carries an
// extra human-readable "description" that PreToolUse/PostToolUse do not, so it is excluded.
func InputDigest(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	if m, ok := v.(map[string]any); ok {
		if c, ok := m["command"].(string); ok {
			v = c
		} else {
			delete(m, "description")
		}
	}
	b, _ := json.Marshal(v) // map keys marshal sorted: canonical
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ClaudeCodeInput is kept as an alias for existing callers.
type ClaudeCodeInput = HookInput

// Tools that only manage the agent's own state or fetch public web content.
var internalTools = map[string]string{
	"TodoWrite": "agent.internal", "Task": "agent.internal", "Agent": "agent.internal",
	"ExitPlanMode": "agent.internal", "EnterPlanMode": "agent.internal", "Skill": "agent.internal",
	"update_plan": "agent.internal", "spawn_agent": "agent.internal",
	"WebSearch": "web.fetch", "WebFetch": "web.fetch",
}

// MCP tools of Claude Code's desktop app that only manage the agent's own state, mapped from their
// exact tool name to their server, so the rest of that server still needs approval. See "Planning
// tools" in docs/agents.md before adding one.
var claudeCodeInternalTools = map[string]string{"mcp__ccd_turn__update_plan": "ccd_turn"}

// Claude Code's built-in tools whose effect stays inside the session: asking the user, task-list
// metadata, loading definitions, returning a result. Matched by exact name, for that adapter only.
// See "Built-in tools" in docs/agents.md before adding one.
var claudeCodeSessionTools = map[string]bool{
	"AskUserQuestion": true, "ToolSearch": true, "TaskCreate": true, "TaskUpdate": true, "TaskGet": true,
	"TaskList": true, "SubagentHandback": true, "ReportFindings": true, "CronList": true,
}

// desktopBuiltIn reports whether Claude Code identifies the server as the desktop app's own. A tool
// name can be chosen by any configured server, but only the host application can register an "sdk"
// server. Missing or unrecognized origin is not trusted.
func desktopBuiltIn(s *MCPServer, name string) bool {
	return s != nil && s.Name == name && s.Source == "sdk" && s.BuiltIn
}

// OriginNote explains why a desktop planning tool still needs approval: it describes the origin that
// was reported. It is empty for every other call.
func OriginNote(in HookInput) string {
	name, ok := claudeCodeInternalTools[in.ToolName]
	if !ok || desktopBuiltIn(in.MCPServer, name) {
		return ""
	}
	if in.MCPServer == nil {
		return "no MCP server origin was reported"
	}
	return fmt.Sprintf("reported MCP server origin: source %.40q, built_in %t", in.MCPServer.Source, in.MCPServer.BuiltIn)
}

// ClaudeCode converts one tool call into one or more canonical actions
// (a shell line such as "a && b" yields one action per segment).
func ClaudeCode(in HookInput, rt Runtime) []Action {
	return convert("claude-code", in, rt)
}

func convert(agent string, in HookInput, rt Runtime) []Action {
	var ti struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		Path         string `json:"path"`
		NotebookPath string `json:"notebook_path"`
	}
	_ = json.Unmarshal(in.ToolInput, &ti)
	wrap := func(b Body) Action { return rt.wrap(agent, b) }

	shell := func() []Action {
		var out []Action
		for _, b := range ClassifyShell(ti.Command) {
			out = append(out, wrap(b))
		}
		return out
	}
	// Monitor runs a shell command, so it gets the Bash rules. Without one it stays unknown.
	if agent == "claude-code" && in.ToolName == "Monitor" && strings.TrimSpace(ti.Command) != "" {
		return shell()
	}
	if agent == "claude-code" && claudeCodeSessionTools[in.ToolName] {
		return []Action{wrap(Body{Type: "agent.internal", Tool: in.ToolName})}
	}

	switch in.ToolName {
	case "Bash":
		return shell()
	case "Read", "Glob", "Grep", "LS":
		return []Action{wrap(Body{Type: "file.read", Paths: nonEmpty(ti.FilePath, ti.Path)})}
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		return []Action{wrap(Body{Type: "file.write", Paths: nonEmpty(ti.FilePath, ti.NotebookPath)})}
	case "apply_patch": // Codex reports every file edit as apply_patch with a patch string
		return []Action{wrap(Body{Type: "file.write", Paths: PatchPaths(ti.Command)})}
	}
	if t, ok := internalTools[in.ToolName]; ok {
		return []Action{wrap(Body{Type: t, Tool: in.ToolName})}
	}
	if name, ok := claudeCodeInternalTools[in.ToolName]; ok && agent == "claude-code" && desktopBuiltIn(in.MCPServer, name) {
		return []Action{wrap(Body{Type: "agent.internal", Tool: in.ToolName})}
	}
	if strings.HasPrefix(in.ToolName, "mcp__") {
		parts := strings.SplitN(strings.TrimPrefix(in.ToolName, "mcp__"), "__", 2)
		b := Body{Type: "mcp.call", Server: parts[0]}
		if len(parts) == 2 {
			b.Tool = parts[1]
		}
		return []Action{wrap(b)}
	}
	// Unknown tool: surface it so default-deny applies instead of silently passing.
	return []Action{wrap(Body{Type: "tool.unknown", Tool: in.ToolName})}
}

var patchFileRe = regexp.MustCompile(`(?m)^\*\*\* (?:Add File|Update File|Delete File|Move to): (.+?)\s*$`)

// PatchPaths extracts every file path touched by a Codex apply_patch payload.
func PatchPaths(patch string) []string {
	var out []string
	for _, m := range patchFileRe.FindAllStringSubmatch(patch, -1) {
		out = append(out, m[1])
	}
	return out
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, v := range s {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

var (
	splitRe  = regexp.MustCompile(`\s*(?:&&|\|\||;|\||\n)\s*`)
	envRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=\S*$`)
	testRe   = regexp.MustCompile(`^(npm|pnpm|yarn)\s+(run\s+)?test\b|^go\s+test\b|^pytest\b|^cargo\s+test\b|^make\s+test\b|^opa\s+test\b`)
	infraRe  = regexp.MustCompile(`^(terraform|tofu)\s+(apply|destroy)\b|^pulumi\s+(up|destroy)\b|^cdk\s+(deploy|destroy)\b|^kubectl\s+(apply|delete)\b|^helm\s+(install|upgrade|uninstall)\b`)
	awsReadV = regexp.MustCompile(`^(describe|list|get|head|search)`)
	// These whole-segment forms have only literal Git metadata after their fixed arguments.
	// Other forms keep the conservative path scan, including commands with redirections.
	gitMessageOnly = regexp.MustCompile(`^git[ \t]+commit[ \t]+(-m|--message)[ \t]+("[^"\\$\x60]*"|'[^']*')$`)
	gitSingleRef   = regexp.MustCompile(`^git[ \t]+push[ \t]+(--dry-run[ \t]+)?[A-Za-z0-9_][A-Za-z0-9_.-]*[ \t]+\+?([A-Za-z0-9_./-]+:)?[A-Za-z0-9_][A-Za-z0-9_./-]*$`)
)

// gitCommand rewrites a git invocation to "git <subcommand> ...": it drops a leading path, wrappers
// such as "command", and git's global options. Anything else is returned unchanged.
func gitCommand(toks []string) []string {
	i := 0
	for i < len(toks) && (toks[i] == "command" || toks[i] == "env" || toks[i] == "nohup" || toks[i] == "time" || envRe.MatchString(toks[i])) {
		i++
	}
	if i == len(toks) || path.Base(strings.Trim(toks[i], `({"'\`)) != "git" {
		return toks
	}
	for i++; i < len(toks) && strings.HasPrefix(toks[i], "-"); i++ {
		switch toks[i] {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env":
			i++ // the option's value is the next word
		}
	}
	return append([]string{"git"}, toks[min(i, len(toks)):]...)
}

// hiddenPaths finds path-like pieces written inside a token: attached redirections (`>file`),
// substitutions (`$(rm file)`), key=value forms (`of=file`, `--output=file`) and values attached to
// a short option (`-ofile`).
func hiddenPaths(toks []string) []string {
	var out []string
	for i, t := range toks {
		pieces := strings.FieldsFunc(t, func(r rune) bool { return strings.ContainsRune("<>=()$`&|{};", r) })
		if i > 0 && len(t) > 2 && t[0] == '-' && t[1] != '-' {
			pieces = append(pieces, t[2:])
		}
		for _, p := range pieces {
			p = strings.Trim(p, `"'`)
			if p == "" || strings.HasPrefix(p, "-") {
				continue
			}
			// The shell joins split quoting (ga""e) and drops escapes; a path may also be spelled
			// with redundant separators. An unchanged token is already in the arguments.
			joined := strings.NewReplacer(`"`, "", `'`, "", `\`, "").Replace(p)
			for _, v := range []string{p, joined, path.Clean(joined)} {
				if v != "" && v != "." && v != t {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

// ClassifyShell splits a shell line and classifies each segment. This is a best-effort
// SOFT control: it cannot see through scripts or interpreters. Hard controls (IAM,
// sandbox, protected branches) must back every policy that matters.
func ClassifyShell(line string) []Body {
	var out []Body
	dir := "" // where an earlier `cd` in this line left the shell
	var segs []string
	cmds, quoted := dataOnly(line)
	if quoted {
		for _, c := range cmds {
			segs = append(segs, c.text)
		}
	} else {
		segs = splitRe.Split(strings.TrimSpace(line), -1)
	}
	reads := quoted && readsOnly(cmds)
	for i, seg := range segs {
		if seg = strings.TrimSpace(seg); seg == "" {
			continue
		}
		b := classifySegment(seg)
		// Policy lets a file.read name governance files; secret paths are denied either way.
		if reads && (cmds[i].words[0] == "cd" || reader(cmds[i].words)) {
			b.Type = "file.read"
		}
		if dir != "" {
			for _, p := range b.Paths {
				if !path.IsAbs(p) {
					b.Paths = append(b.Paths, path.Join(dir, p))
				}
			}
		}
		out = append(out, b)
		if f := strings.Fields(strings.TrimLeft(seg, "({ ")); len(f) > 1 && (f[0] == "cd" || f[0] == "pushd") {
			if target := strings.Trim(f[1], `"')}`); path.IsAbs(target) {
				dir = target
			} else {
				dir = path.Join(dir, target)
			}
		}
	}
	if len(out) == 0 {
		out = append(out, Body{Type: "shell.execute"})
	}
	return out
}

func classifySegment(seg string) Body {
	toks := strings.Fields(seg)
	for len(toks) > 0 && (envRe.MatchString(toks[0]) || toks[0] == "sudo") {
		toks = toks[1:]
	}
	// Git is matched on its subcommand, however it was invoked. Paths still come from toks as written.
	words := gitCommand(toks)
	cmd := strings.Join(words, " ")
	pathToks := toks
	if gitMessageOnly.MatchString(seg) {
		pathToks = toks[:3]
	} else if gitSingleRef.MatchString(seg) {
		pathToks = toks[:len(toks)-1]
	}
	var args, paths []string
	for _, t := range pathToks[min(1, len(pathToks)):] {
		t = strings.Trim(t, `"'`)
		if t != "" && !strings.HasPrefix(t, "-") {
			args = append(args, t)
		}
	}
	paths = append(args, hiddenPaths(pathToks)...)
	paths = append(paths, transferTargets(toks)...)
	// `git -C dir`, `make -C dir` and the like resolve the other arguments inside dir.
	for i := 0; i+1 < len(toks); i++ {
		if toks[i] == "-C" {
			dir := strings.Trim(toks[i+1], `"'`)
			for _, p := range paths {
				if !path.IsAbs(p) {
					paths = append(paths, path.Join(dir, p))
				}
			}
		}
	}
	base := Body{Type: "shell.execute", Command: seg, Paths: paths}

	switch {
	case infraRe.MatchString(cmd):
		return Body{Type: "infra.apply", Resource: toks[0], Operation: toks[1], Command: seg, Paths: paths}
	case isSigning(toks):
		return Body{Type: "evidence.sign", Command: seg, Paths: paths}
	case strings.HasPrefix(cmd, "git push"):
		return gitPush(words, seg, paths)
	case strings.HasPrefix(cmd, "git commit"):
		base.Type = "git.commit"
	case strings.HasPrefix(cmd, "gh pr create"):
		base.Type = "git.pr.create"
	case strings.HasPrefix(cmd, "gh pr merge"):
		base.Type = "git.pr.merge"
	case len(toks) >= 3 && toks[0] == "aws":
		verb := toks[2]
		base.Resource, base.Operation = "aws."+toks[1], verb
		base.Type = "cloud.resource.modify"
		if awsReadV.MatchString(verb) {
			base.Type = "cloud.resource.read"
		}
	case testRe.MatchString(cmd):
		base.Type = "test.execute"
	}
	return base
}

func gitPush(toks []string, seg string, paths []string) Body {
	// A push line can still redirect into a file, so path rules see its paths too.
	b := Body{Type: "git.push", Command: seg, Paths: paths}
	var pos []string
	for _, t := range toks[2:] {
		switch {
		case t == "--force" || t == "-f" || strings.HasPrefix(t, "--force-with-lease"):
			b.Type = "git.force_push"
		case strings.HasPrefix(t, "+"):
			b.Type = "git.force_push"
			pos = append(pos, strings.TrimPrefix(t, "+"))
		case !strings.HasPrefix(t, "-"):
			pos = append(pos, t)
		}
	}
	// positional args: [remote [refspec...]]
	if len(pos) >= 2 {
		ref := pos[len(pos)-1]
		if i := strings.LastIndex(ref, ":"); i >= 0 {
			ref = ref[i+1:]
		}
		b.Ref = strings.TrimPrefix(ref, "refs/heads/")
	}
	return b
}

// isSigning matches commands that would produce an attestation: cosign signing/attesting, and
// "gae evidence export --sign". Attestations must come from a person, never from the agent.
func isSigning(toks []string) bool {
	if len(toks) == 0 {
		return false
	}
	base := toks[0][strings.LastIndex(toks[0], "/")+1:]
	switch base {
	case "cosign":
		for _, t := range toks[1:] {
			if strings.HasPrefix(t, "sign") || t == "attest" || t == "attest-blob" {
				return true
			}
		}
	case "gae":
		if len(toks) > 2 && toks[1] == "evidence" && toks[2] == "export" {
			for _, t := range toks[3:] {
				if t == "--sign" || t == "-sign" || strings.HasPrefix(t, "--sign=") || strings.HasPrefix(t, "-sign=") {
					return true
				}
			}
		}
	}
	return false
}
