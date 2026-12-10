package main

import (
	"os"
	"strings"
	"testing"

	"github.com/movila/gae/internal/config"
)

func TestInitProfiles(t *testing.T) {
	for _, tc := range []struct {
		name           string
		args           []string
		wantTemplate   string
		requiresTaskID bool
	}{
		{name: "default", wantTemplate: config.Template},
		{name: "lightweight", args: []string{"--profile", "lightweight"}, wantTemplate: config.Template},
		{name: "team", args: []string{"--profile", "team"}, wantTemplate: config.TeamTemplate, requiresTaskID: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)

			if err := cmdInit(tc.args); err != nil {
				t.Fatal(err)
			}
			yaml, err := os.ReadFile(config.FileName)
			if err != nil || string(yaml) != tc.wantTemplate {
				t.Fatalf("unexpected generated config: %v\n%s", err, yaml)
			}
			cfg, found, err := config.Load(dir)
			if err != nil || !found {
				t.Fatalf("load generated config: found=%t, err=%v", found, err)
			}
			if cfg.Spec.Policy.RequireTaskID != tc.requiresTaskID {
				t.Fatalf("requireTaskId = %t, want %t", cfg.Spec.Policy.RequireTaskID, tc.requiresTaskID)
			}
		})
	}
}

func TestInitRejectsUnsupportedProfileBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	err := cmdInit([]string{"--profile", "enterprise"})
	if err == nil || !strings.Contains(err.Error(), "lightweight or team") {
		t.Fatalf("expected an error naming supported profiles, got %v", err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("unexpected files after invalid profile: %v, %v", files, err)
	}
}
