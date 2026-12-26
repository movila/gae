package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/movila/gae/internal/config"
	"github.com/movila/gae/internal/controls"
	"github.com/movila/gae/internal/workspace"
)

func cmdDoctor(args []string) error {
	flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
	showCatalog := flags.Bool("catalog", false, "print the exact bytes of the embedded catalog")
	taskContext := flags.String("task-context", "", "assess a GitHub issue or PR JSON snapshot (file or - for stdin)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected doctor argument %q", flags.Arg(0))
	}
	if *showCatalog {
		_, err := fmt.Print(controls.Manifest())
		return err
	}
	ws, err := workspace.Resolve(".")
	if err != nil {
		return err
	}
	cfg, found, err := config.LoadForDoctor(ws.Root)
	if err != nil {
		return err
	}
	adoption, err := controls.ParseAdoption(cfg.Spec.Controls)
	if err != nil {
		return fmt.Errorf("%s: %w", config.FileName, err)
	}
	fmt.Println("Workspace:", ws.Root)
	var candidateHead string
	if ws.IsGit {
		branch, head, err := ws.Head()
		if err != nil {
			return err
		}
		candidateHead = head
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
	if adoption != nil {
		reportControls(ws, adoption)
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "task-context" {
			reportTaskContext(*taskContext, ws.Root, candidateHead, os.Getenv("GAE_TASK_ID"))
		}
	})
	return nil
}

func reportControls(ws workspace.Workspace, adoption *controls.Adoption) {
	fmt.Println("Control catalog:", adoption.Digest)
	if adoption.Modularity == nil {
		return
	}
	fmt.Printf("%s declared (warn)\n", controls.ModularityID)
	if !ws.IsGit {
		fmt.Println("  assessment  unavailable (no Git worktree for tracked source)")
		fmt.Println("  unverified  warning behavior was not assessed")
		return
	}
	modularity := adoption.Modularity
	fmt.Printf("  configured  Git worktree %q, tracked Go source, threshold %d lines\n", ws.Root, modularity.MaxFileLines)
	report := modularity.Scan(ws.Root)
	for _, warning := range report.Warnings {
		fmt.Printf("  warn  %q has %d lines (threshold %d)\n", warning.Path, warning.Lines, modularity.MaxFileLines)
	}
	if len(report.Problems) > 0 {
		fmt.Println("  assessment  incomplete")
		for _, problem := range report.Problems {
			fmt.Printf("    %v\n", problem)
		}
		fmt.Println("  unverified  warning behavior has incomplete assessment coverage")
		return
	}
	if len(report.Warnings) == 0 {
		fmt.Println("  assessment  complete (no files exceeded the threshold)")
		fmt.Println("  unverified  warning behavior was not exercised")
		return
	}
	fmt.Println("  assessment  complete")
	fmt.Println("  verified  advisory warnings reported for the current worktree")
}
