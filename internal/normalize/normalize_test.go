package normalize

import (
	"encoding/json"
	"testing"
)

func TestClassifyShell(t *testing.T) {
	cases := []struct{ line, typ, ref string }{
		{"go test ./...", "test.execute", ""},
		{"terraform apply -auto-approve", "infra.apply", ""},
		{"FOO=1 sudo terraform destroy", "infra.apply", ""},
		{"git push origin main", "git.push", "main"},
		{"git push origin HEAD:refs/heads/feat/x", "git.push", "feat/x"},
		{"git push -f origin feat/x", "git.force_push", "feat/x"},
		{"git push origin +main", "git.force_push", "main"},
		{"gh pr merge 3", "git.pr.merge", ""},
		{"aws ec2 describe-instances", "cloud.resource.read", ""},
		{"aws s3 rb s3://x", "cloud.resource.modify", ""},
		{"echo hi", "shell.execute", ""},
		{"cosign sign-blob --yes f.jsonl", "evidence.sign", ""},
		{"/usr/local/bin/cosign attest --predicate p image", "evidence.sign", ""},
		{"gae evidence export --sign", "evidence.sign", ""},
		{"./bin/gae evidence export --session a --sign", "evidence.sign", ""},
		{"gae evidence export", "shell.execute", ""},
		{"cosign verify-blob f", "shell.execute", ""},
	}
	for _, c := range cases {
		got := ClassifyShell(c.line)
		if len(got) != 1 || got[0].Type != c.typ || got[0].Ref != c.ref {
			t.Errorf("%q: got %+v, want %s/%s", c.line, got, c.typ, c.ref)
		}
	}
}

func TestChainedCommandsYieldOneActionEach(t *testing.T) {
	got := ClassifyShell("go test ./... && git push origin main")
	if len(got) != 2 || got[0].Type != "test.execute" || got[1].Ref != "main" {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestInputDigestIgnoresPermissionDescription(t *testing.T) {
	pre := json.RawMessage(`{"command":"gh pr merge 4"}`)
	perm := json.RawMessage(`{"command":"gh pr merge 4","description":"needs network"}`)
	if InputDigest(pre) == "" || InputDigest(pre) != InputDigest(perm) {
		t.Fatal("the same command must digest identically with or without a description")
	}
	if InputDigest(pre) == InputDigest(json.RawMessage(`{"command":"gh pr merge 5"}`)) {
		t.Fatal("different commands must differ")
	}
	a := InputDigest(json.RawMessage(`{"b":1,"a":2}`))
	b := InputDigest(json.RawMessage(`{"a":2,"b":1,"description":"x"}`))
	if a != b {
		t.Fatal("key order and description must not matter for non-shell input")
	}
}
