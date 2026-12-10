// Command gae is the Governed Agentic Engineering CLI.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/movila/gae/internal/attest"
	"github.com/movila/gae/internal/ci"
	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/engine"
	"github.com/movila/gae/internal/evidence"
	"github.com/movila/gae/internal/normalize"
	"github.com/movila/gae/internal/workspace"
)

// version is set at release time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

const usage = `gae – one governance framework, any coding agent

Usage:
  gae version                      print the version
  gae init [--profile PROFILE]     write gae.yaml (lightweight or team)
  gae eval [-f action.json]        evaluate a canonical action (stdin if no -f)
  gae hook <claude-code|codex>     PreToolUse hook (reads stdin)
  gae agent configure <agent> [--defer-approval]
                                   install hooks (.claude/settings.json or .codex/hooks.json)
  gae ci check --base REF          CI gate: enforce policy on a pull request's changes + evidence
  gae evidence export [--session ID] [--sign]
                                   copy verified session logs into the evidence dir; --sign attests them (Sigstore)
  gae evidence verify FILE...      verify hash chains (set GAE_EVIDENCE_KEY for signed logs)
  gae doctor                       show workspace and repository readiness

Flags (eval, hook):
  --policies DIR   use policy packs from DIR instead of the embedded ones
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "version", "--version":
		fmt.Println(version)
	case "init":
		err = cmdInit(os.Args[2:])
	case "eval":
		err = cmdEval(os.Args[2:])
	case "hook":
		err = cmdHook(os.Args[2:])
	case "agent":
		err = cmdAgent(os.Args[2:])
	case "ci":
		err = cmdCI(os.Args[2:])
	case "evidence":
		err = cmdEvidence(os.Args[2:])
	case "doctor":
		err = cmdDoctor()
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gae:", err)
		os.Exit(1)
	}
}

func cmdInit(args []string) error {
	fl := flag.NewFlagSet("init", flag.ExitOnError)
	profile := fl.String("profile", "lightweight", "configuration preset (lightweight or team)")
	_ = fl.Parse(args)
	if fl.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q (use --profile lightweight or --profile team)", fl.Arg(0))
	}

	var template string
	switch *profile {
	case "lightweight":
		template = config.Template
	case "team":
		template = config.TeamTemplate
	default:
		return fmt.Errorf("unknown init profile %q (choose lightweight or team)", *profile)
	}

	file, err := os.OpenFile(config.FileName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if os.IsExist(err) {
		return fmt.Errorf("%s already exists", config.FileName)
	}
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(template)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, os.Remove(config.FileName))
	}
	fmt.Println("wrote", config.FileName)
	// Local session logs stay out of git; only exported evidence (gae-evidence/) is committed.
	if b, _ := os.ReadFile(".gitignore"); !strings.Contains(string(b), ".gae/") {
		f, err := os.OpenFile(".gitignore", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		pre := ""
		if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
			pre = "\n"
		}
		if _, err := f.WriteString(pre + ".gae/\n"); err != nil {
			return err
		}
		fmt.Println("added .gae/ to .gitignore")
	}
	return nil
}

func cmdEval(args []string) error {
	fl := flag.NewFlagSet("eval", flag.ExitOnError)
	file := fl.String("f", "", "action JSON file")
	pol := fl.String("policies", "", "policy directory")
	_ = fl.Parse(args)
	var r io.Reader = os.Stdin
	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			return err
		}
		defer f.Close()
		r = f
	}
	var action any
	if err := json.NewDecoder(r).Decode(&action); err != nil {
		return fmt.Errorf("invalid action JSON: %w", err)
	}
	ws, err := workspace.Resolve(".")
	if err != nil {
		return err
	}
	cfg, _, err := config.Load(ws.Root)
	if err != nil {
		return err
	}
	e, err := engine.New(context.Background(), *pol, cfg.Data())
	if err != nil {
		return err
	}
	d, err := e.Evaluate(context.Background(), action)
	if err != nil {
		return err
	}
	out, _ := json.MarshalIndent(d, "", "  ")
	fmt.Println(string(out))
	if d.Result == engine.Deny {
		os.Exit(3)
	}
	if d.Result == engine.Approval {
		os.Exit(4)
	}
	return nil
}

type hookOutput struct {
	HookSpecificOutput struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
}

func emit(decision, reason string) {
	var o hookOutput
	o.HookSpecificOutput.HookEventName = "PreToolUse"
	o.HookSpecificOutput.PermissionDecision = decision
	o.HookSpecificOutput.PermissionDecisionReason = reason
	_ = json.NewEncoder(os.Stdout).Encode(o)
}

// hookDecision maps a policy result to the agent's hook vocabulary.
// Codex PreToolUse does not support "ask" (it errors and lets the call run), so approval
// becomes deny there rather than failing open.
func hookDecision(agent string, r engine.Result) string {
	switch r {
	case engine.Deny:
		return "deny"
	case engine.Approval:
		if agent == "codex" {
			return "deny"
		}
		return "ask"
	}
	return "allow"
}

// evaluate normalizes one hook payload and returns the combined decision, logging each action.
func evaluate(agent, policyDir string, in normalize.HookInput) (engine.Decision, error) {
	ws, err := workspace.Resolve(in.Cwd)
	if err != nil {
		return engine.Decision{}, err
	}
	cfg, _, err := config.Load(ws.Root)
	if err != nil {
		return engine.Decision{}, err
	}
	e, err := engine.New(context.Background(), policyDir, cfg.Data())
	if err != nil {
		return engine.Decision{}, err
	}
	rt := normalize.Runtime{Config: cfg, TaskID: os.Getenv("GAE_TASK_ID"), SessionID: in.SessionID}
	conv := normalize.ClaudeCode
	if !strings.HasPrefix(agent, "claude-code") {
		conv = normalize.Codex
	}
	var decisions []engine.Decision
	for _, a := range conv(in, rt) {
		d, err := e.Evaluate(context.Background(), a)
		if err != nil {
			return engine.Decision{}, err
		}
		decisions = append(decisions, d)
		logDecision(ws.Root, in.SessionID, evidence.Entry{
			Hook: hookEvent(agent, in), Action: a, Decision: d,
			ToolUseID: in.ToolUseID, TurnID: in.TurnID, ToolName: in.ToolName, InputDigest: normalize.InputDigest(in.ToolInput),
		})
	}
	return engine.Worst(decisions), nil
}

func hookEvent(agent string, in normalize.HookInput) string {
	switch agent {
	case "codex-permission":
		return "PermissionRequest"
	case "codex-post", "claude-code-post":
		// Claude Code reports tools that started and then failed as a separate event.
		if in.EventName == "PostToolUseFailure" {
			return "PostToolUseFailure"
		}
		return "PostToolUse"
	}
	return "PreToolUse"
}

// emitPermission answers a Codex PermissionRequest hook. GAE only ever denies here: printing
// nothing hands the request back to Codex's normal approval prompt, and an "allow" from GAE
// would skip the human review that "approval" decisions exist to guarantee.
func emitPermission(deny bool, reason string) {
	if !deny {
		return
	}
	out := map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PermissionRequest",
		"decision":      map[string]any{"behavior": "deny", "message": reason},
	}}
	_ = json.NewEncoder(os.Stdout).Encode(out)
}

// cmdHook fails closed: any internal error becomes a deny.
func cmdHook(args []string) error {
	if len(args) < 1 || (args[0] != "claude-code" && args[0] != "codex" && args[0] != "codex-permission" && args[0] != "codex-post" && args[0] != "claude-code-post") {
		return fmt.Errorf("usage: gae hook <claude-code|claude-code-post|codex|codex-permission|codex-post> [--defer-approval]")
	}
	agent := args[0]
	fl := flag.NewFlagSet("hook", flag.ExitOnError)
	pol := fl.String("policies", "", "policy directory")
	defer_ := fl.Bool("defer-approval", false, "codex: let Codex's own approval prompt handle 'approval' results (needs the PermissionRequest hook)")
	_ = fl.Parse(args[1:])

	var in normalize.HookInput
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		return failHook(agent, err)
	}
	if agent == "codex-post" || agent == "claude-code-post" {
		// The tool has already run: record it, never answer. Printing nothing leaves Codex unchanged,
		// and a logging problem must not alter the tool result.
		if _, err := evaluate(agent, *pol, in); err != nil {
			fmt.Fprintln(os.Stderr, "gae: post-tool-use:", err)
		}
		return nil
	}
	final, err := evaluate(agent, *pol, in)
	if err != nil {
		return failHook(agent, err)
	}
	reason := fmt.Sprintf("GAE: %v", final.Reasons)

	if agent == "codex-permission" {
		emitPermission(final.Result == engine.Deny, reason)
		return nil
	}
	if agent == "codex" && final.Result == engine.Approval {
		if *defer_ {
			return nil // no decision: Codex continues to its approval flow, where our PermissionRequest hook runs
		}
		reason += " (approval is unsupported in Codex PreToolUse; blocked instead. See --defer-approval)"
	}
	emit(hookDecision(agent, final.Result), reason)
	return nil
}

func failHook(agent string, err error) error {
	reason := "GAE failed closed: " + err.Error()
	if agent == "codex-permission" {
		emitPermission(true, reason)
	} else {
		emit("deny", reason)
	}
	return nil
}

// logDecision records the decision in the session's hash-chained evidence log. Logging is best effort:
// an audit-log failure must not turn a correct policy decision into a different one.
func logDecision(dir, session string, e evidence.Entry) {
	if err := evidence.Append(filepath.Join(dir, ".gae", "sessions"), session, e, evidence.Key()); err != nil {
		fmt.Fprintln(os.Stderr, "gae: evidence log:", err)
	}
}

func cmdAgent(args []string) error {
	if len(args) < 2 || args[0] != "configure" {
		return fmt.Errorf("usage: gae agent configure <claude-code|codex>")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var path string
	switch args[1] {
	case "claude-code":
		path = filepath.Join(".claude", "settings.json")
	case "codex":
		path = filepath.Join(".codex", "hooks.json")
	default:
		return fmt.Errorf("unknown agent %q", args[1])
	}
	settings := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &settings); err != nil {
			return fmt.Errorf("%s is not valid JSON: %w", path, err)
		}
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	fl := flag.NewFlagSet("configure", flag.ExitOnError)
	deferApproval := fl.Bool("defer-approval", false, "codex: route 'approval' decisions to Codex's own prompt")
	_ = fl.Parse(args[2:])
	if *deferApproval && args[1] != "codex" {
		return fmt.Errorf("--defer-approval only applies to codex")
	}
	entry := func(cmd string) []any {
		return []any{map[string]any{
			"matcher": "*",
			"hooks":   []any{map[string]any{"type": "command", "command": cmd, "timeout": 30}},
		}}
	}
	pre := exe + " hook " + args[1]
	if *deferApproval {
		pre += " --defer-approval"
	}
	hooks["PreToolUse"] = entry(pre)
	if args[1] == "claude-code" {
		// Records what actually ran. PostToolUse fires only on success; failed runs (e.g. a non-zero
		// exit) arrive as PostToolUseFailure, and both mean "the tool executed".
		post := entry(exe + " hook claude-code-post")
		hooks["PostToolUse"] = post
		hooks["PostToolUseFailure"] = post
	}
	if args[1] == "codex" {
		// Extra deny layer; also where deferred approvals are enforced.
		hooks["PermissionRequest"] = entry(exe + " hook codex-permission")
		// Records what actually ran, so CI can compare decisions with executions.
		hooks["PostToolUse"] = entry(exe + " hook codex-post")
	}
	settings["hooks"] = hooks
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, _ := json.MarshalIndent(settings, "", "  ")
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Println("installed PreToolUse hook in", path)
	if args[1] == "codex" {
		fmt.Println("next: open Codex in this repo and run /hooks to review and trust the hook (untrusted hooks do not run).")
		if *deferApproval {
			fmt.Println("approvals: 'approval' decisions go to Codex's own prompt. GAP: if Codex decides a call needs no approval")
			fmt.Println("           (e.g. the sandbox already permits it), the prompt never appears and the call runs.")
		} else {
			fmt.Println("approvals: 'approval' decisions are blocked (Codex PreToolUse cannot ask). Use --defer-approval to prompt instead.")
		}
	}
	fmt.Println("note: hooks are a SOFT control; back them with sandboxing, IAM and protected branches.")
	return nil
}

// cmdCI is the hard gate for pull requests. Exit 0 = pass, 1 = fail (so it works as a required check).
func cmdCI(args []string) error {
	if len(args) < 1 || args[0] != "check" {
		return fmt.Errorf("usage: gae ci check --base REF [--head REF] [--author LOGIN] [--reviews FILE]")
	}
	fl := flag.NewFlagSet("ci check", flag.ExitOnError)
	base := fl.String("base", "", "base ref the PR targets, e.g. origin/main (required)")
	head := fl.String("head", "HEAD", "head ref")
	author := fl.String("author", "", "PR author login (their own approval does not count)")
	reviews := fl.String("reviews", "", "JSON file from the GitHub 'list reviews' API")
	pol := fl.String("policies", "", "policy directory")
	asJSON := fl.Bool("json", false, "print the report as JSON")
	noEvidence := fl.Bool("no-evidence", false, "skip evidence checks")
	_ = fl.Parse(args[1:])
	if *base == "" {
		return fmt.Errorf("--base is required")
	}
	ws, err := workspace.Resolve(".")
	if err != nil {
		return err
	}
	cfg, _, err := config.Load(ws.Root)
	if err != nil {
		return err
	}
	e, err := engine.New(context.Background(), *pol, cfg.Data())
	if err != nil {
		return err
	}
	files, err := ci.ChangedFiles(ws.Root, *base, *head)
	if err != nil {
		return err
	}
	rs, err := ci.LoadReviews(*reviews)
	if err != nil {
		return err
	}
	rt := normalize.Runtime{Config: cfg}
	rep, err := ci.Check(context.Background(), e, rt, files, rs, *author)
	if err != nil {
		return err
	}
	if !*noEvidence {
		agentCommits, err := ci.AgentCommits(ws.Root, *base, *head, cfg.Spec.CI.AgentCommitPatterns)
		if err != nil {
			return err
		}
		staging, err := os.MkdirTemp("", "gae-ci-evidence-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(staging)
		evFiles, err := ci.StageEvidence(ws.Root, *head, cfg.Spec.CI.EvidenceDir, staging, files, cfg.Spec.CI.Attestation.Required)
		if err != nil {
			return err
		}
		var verify func(string) (string, error)
		if at := cfg.Spec.CI.Attestation; at.Required {
			pol := attest.Policy{Mode: at.Mode, PublicKeyPEM: at.PublicKey}
			for _, id := range at.Identities {
				pol.Identities = append(pol.Identities, attest.Identity{Issuer: id.Issuer, Subject: id.Subject})
			}
			if err := pol.Validate(); err != nil {
				return err // misconfigured attestation must fail the gate, not skip the check
			}
			verify = func(f string) (string, error) { return attest.Verify(f, pol) }
		}
		rep = rep.WithEvidence(ci.CheckEvidence(context.Background(), e, evFiles, evidence.Key(), agentCommits, verify))
	}
	if *asJSON {
		out, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Print(rep.Markdown())
	}
	if p := os.Getenv("GITHUB_STEP_SUMMARY"); p != "" {
		if f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644); err == nil {
			_, _ = f.WriteString(rep.Markdown())
			f.Close()
		}
	}
	if !rep.Pass {
		return fmt.Errorf("CI gate rejected the change")
	}
	return nil
}

func cmdEvidence(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: gae evidence <export|verify>")
	}
	key := evidence.Key()
	switch args[0] {
	case "verify":
		if len(args) < 2 {
			return fmt.Errorf("usage: gae evidence verify FILE...")
		}
		bad := 0
		for _, f := range args[1:] {
			es, err := evidence.Verify(f, key)
			if err != nil {
				fmt.Println("FAIL", err)
				bad++
				continue
			}
			fmt.Printf("ok   %s (%d entries, head %s)\n", f, len(es), es[len(es)-1].Hash[:12])
		}
		if bad > 0 {
			os.Exit(1)
		}
		return nil
	case "export":
		fl := flag.NewFlagSet("evidence export", flag.ExitOnError)
		session := fl.String("session", "", "export only this session (default: all)")
		sign := fl.Bool("sign", false, "sign each exported file with Sigstore (run this yourself, not from an agent)")
		keyPath := fl.String("key", "", "sign with this cosign private key instead of keyless (weaker; see README)")
		_ = fl.Parse(args[1:])
		ws, err := workspace.Resolve(".")
		if err != nil {
			return err
		}
		cfg, _, err := config.Load(ws.Root)
		if err != nil {
			return err
		}
		files, exportRoot, err := findExportLogs(ws, *session)
		if err != nil {
			return err
		}
		destDir := cfg.Spec.CI.EvidenceDir
		if !filepath.IsAbs(destDir) && exportRoot != ws.Directory {
			destDir = filepath.Join(exportRoot, destDir)
		}
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			return err
		}
		for _, f := range files {
			if _, err := evidence.Verify(f, key); err != nil {
				return fmt.Errorf("refusing to export a log that does not verify: %w", err)
			}
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			dst := filepath.Join(destDir, filepath.Base(f))
			if old, err := os.ReadFile(dst); err == nil && string(old) != string(b) {
				if _, err := os.Stat(attest.BundlePath(dst)); err == nil {
					os.Remove(attest.BundlePath(dst)) // the old signature no longer matches
					fmt.Println("removed stale attestation", attest.BundlePath(dst))
				}
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				return err
			}
			fmt.Println("exported", dst)
			if *sign {
				mode := cfg.Spec.CI.Attestation.Mode
				if *keyPath != "" {
					mode = attest.ModeKey
				}
				if err := attest.Sign(dst, mode, *keyPath); err != nil {
					return err
				}
				fmt.Println("signed  ", attest.BundlePath(dst))
			}
		}
		fmt.Println("commit these files (and any .bundle attestations) with your pull request.")
		if !*sign && cfg.Spec.CI.Attestation.Required {
			fmt.Println("note: attestation is required by gae.yaml; rerun with --sign.")
		}
		if key == nil {
			fmt.Println("note: logs are not signed (GAE_EVIDENCE_KEY unset); they only prove integrity against accidents.")
		}
		return nil
	}
	return fmt.Errorf("unknown evidence command %q", args[0])
}

func cmdDoctor() error {
	ws, err := workspace.Resolve(".")
	if err != nil {
		return err
	}
	cfg, found, err := config.Load(ws.Root)
	if err != nil {
		return err
	}
	fmt.Println("Workspace:", ws.Root)
	if ws.IsGit {
		branch, head, err := ws.Head()
		if err != nil {
			return err
		}
		if branch != "" && slices.Contains(cfg.Spec.Policy.ProtectedBranches, branch) {
			fmt.Printf("  warn  checked out on protected branch %q\n", branch)
		}
		if branch == "" {
			branch = "(detached HEAD)"
		}
		if head == "" {
			head = "(unborn branch)"
		}
		fmt.Println("Branch:", branch)
		fmt.Println("HEAD:", head)
	} else {
		fmt.Println("Git: standalone mode")
	}
	taskID := os.Getenv("GAE_TASK_ID")
	if taskID == "" {
		taskID = "(unset)"
	}
	fmt.Println("Task:", taskID)

	check := func(ok bool, okMsg, badMsg string) {
		if ok {
			fmt.Println("  ok  ", okMsg)
		} else {
			fmt.Println("  warn", badMsg)
		}
	}
	exists := func(p string) bool {
		_, err := os.Stat(filepath.Join(ws.Root, p))
		return err == nil
	}
	check(found, "gae.yaml present", "gae.yaml missing (run gae init)")
	check(exists(".claude/settings.json"), "Claude Code settings present", "Claude Code hook not configured (gae agent configure claude-code)")
	check(exists(".codex/hooks.json"), "Codex hooks present (trust them via /hooks)", "Codex hook not configured (gae agent configure codex)")
	check(exists("AGENTS.md") || exists("CLAUDE.md"), "agent instructions present", "AGENTS.md / CLAUDE.md missing")
	check(exists("docs/adr") || exists("docs/architecture.md"), "architecture context present", "architecture decisions missing")
	check(exists(".github/workflows"), "CI workflows present", "no CI workflows (hard control for delivery gates missing)")
	check(!exists(".env"), "no .env in repository root", ".env present: agents are denied access, but keep secrets out of the workspace")
	return nil
}
