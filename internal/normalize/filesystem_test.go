package normalize

import (
	"slices"
	"testing"
)

func TestTransferPaths(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		want          []string
	}{
		{"absolute source and working directory", "cp -R /var/fixtures/profile .", []string{"/var/fixtures/profile", "profile"}},
		{"lowercase recursion", "cp -r /var/fixtures/settings .", []string{"/var/fixtures/settings", "settings"}},
		{"relative parent source", "cp -R ../fixtures/automation .", []string{"../fixtures/automation", "automation"}},
		{"explicit current directory", "cp -R fixtures/profile ./", []string{"fixtures/profile", "profile"}},
		{"existing directory alternative", "cp -R tree/profile backup", []string{"tree/profile", "backup", "backup/profile"}},
		{"multiple sources", "cp -R tree/profile tree/settings backup/", []string{"backup/profile", "backup/settings"}},
		{"move to a directory", "mv tree/profile backup", []string{"tree/profile", "backup/profile"}},
		{"link to a directory", "ln -s tree/profile backup", []string{"tree/profile", "backup/profile"}},
		{"unknown options preserve operands", "cp --unknown tree/profile backup", []string{"tree/profile", "backup"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyShell(tc.command)
			if len(got) != 1 {
				t.Fatalf("got %d actions, want 1", len(got))
			}
			for _, want := range tc.want {
				if !slices.Contains(got[0].Paths, want) {
					t.Errorf("paths lack %q: %v", want, got[0].Paths)
				}
			}
		})
	}
}
