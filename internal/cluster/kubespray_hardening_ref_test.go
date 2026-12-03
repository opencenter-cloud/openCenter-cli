package cluster

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runRoleFixtureGit runs a plain git command against a fixture repository built
// for the test.
func runRoleFixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestKubesprayPinnedHardeningRefIsResolvableAndDetachable is the regression
// guard for the kubespray-prepare failure
// `git checkout: --detach does not take a path argument 'origin/stable/2026.02'`.
// It runs the real git commands against a local fixture that reproduces the
// production shape: a shallow single-branch clone whose only ref is the branch it
// was cloned with, plus a pinned slash-bearing branch on the remote. It asserts
// the pinned ref exists upstream and that the fetch/rev-parse/checkout sequence
// lands the worktree on it, detached.
func TestKubesprayPinnedHardeningRefIsResolvableAndDetachable(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "remote")
	if err := os.MkdirAll(remote, 0o700); err != nil {
		t.Fatal(err)
	}
	runRoleFixtureGit(t, remote, "init", "-q", "--initial-branch=master", ".")
	runRoleFixtureGit(t, remote, "config", "user.email", "fixture@example.test")
	runRoleFixtureGit(t, remote, "config", "user.name", "fixture")
	if err := os.WriteFile(filepath.Join(remote, "main.yml"), []byte("---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runRoleFixtureGit(t, remote, "add", "main.yml")
	runRoleFixtureGit(t, remote, "commit", "-q", "-m", "master work")
	runRoleFixtureGit(t, remote, "checkout", "-q", "-b", ansibleHardeningVersion)
	if err := os.WriteFile(filepath.Join(remote, "hardening.yml"), []byte("---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runRoleFixtureGit(t, remote, "add", "hardening.yml")
	runRoleFixtureGit(t, remote, "commit", "-q", "-m", "hardening work")
	wantCommit := runRoleFixtureGit(t, remote, "rev-parse", "HEAD")
	runRoleFixtureGit(t, remote, "checkout", "-q", "master")

	// Production clone shape: shallow, single branch, so the pinned branch is
	// not present locally at all.
	role := filepath.Join(root, "state", "inventory", "roles", "ansible-hardening")
	if err := os.MkdirAll(filepath.Dir(role), 0o700); err != nil {
		t.Fatal(err)
	}
	runRoleFixtureGit(t, root, "clone", "-q", "--depth", "1", "--branch", "master", remote, role)
	if _, err := os.Stat(filepath.Join(role, "hardening.yml")); err == nil {
		t.Fatal("fixture clone unexpectedly contains the pinned branch worktree")
	}

	lifecycle := &kubesprayLifecycle{
		runner:        newExecLifecycleCommandRunner(),
		stateDir:      filepath.Join(root, "state"),
		inventoryPath: filepath.Join(root, "state", "inventory"),
		osHardening:   true,
	}
	if err := lifecycle.prepareOSHardeningContext(context.Background()); err != nil {
		t.Fatalf("prepareOSHardeningContext() error = %v", err)
	}

	if got := runRoleFixtureGit(t, role, "rev-parse", "HEAD"); got != wantCommit {
		t.Fatalf("checked out HEAD = %s, want %s (%s)", got, wantCommit, ansibleHardeningVersion)
	}
	if _, err := os.Stat(filepath.Join(role, "hardening.yml")); err != nil {
		t.Fatalf("pinned branch worktree missing after checkout: %v", err)
	}
	// Detached: a checkout that created a local branch would be left behind and
	// conflict on the next resume.
	if branch := runRoleFixtureGit(t, role, "rev-parse", "--abbrev-ref", "HEAD"); branch != "HEAD" {
		t.Fatalf("worktree is on branch %q, want detached HEAD", branch)
	}
}

// TestKubesprayHardeningPinnedRefExistsUpstream proves the pin names a branch
// that upstream actually publishes. Upstream branches `stable/<YY>.<M>` with a
// single-digit month, so a `stable/2026.02`-style pin resolves to nothing and the
// prepare step dies with a git error that reads like an invocation bug.
func TestKubesprayHardeningPinnedRefExistsUpstream(t *testing.T) {
	if month := ansibleHardeningVersion[strings.LastIndexAny(ansibleHardeningVersion, ".")+1:]; len(month) != 1 {
		t.Fatalf("ansibleHardeningVersion = %q, want a single-digit month (upstream has no zero-padded months)", ansibleHardeningVersion)
	}
	out, err := exec.Command("git", "ls-remote", "--heads", ansibleHardeningRepositoryURL, "refs/heads/"+ansibleHardeningVersion).CombinedOutput()
	if err != nil {
		t.Skipf("git ls-remote %s unavailable: %v", ansibleHardeningRepositoryURL, err)
	}
	if !strings.Contains(string(out), "refs/heads/"+ansibleHardeningVersion) {
		t.Fatalf("pinned ref refs/heads/%s is not published by %s:\n%s", ansibleHardeningVersion, ansibleHardeningRepositoryURL, out)
	}
}
