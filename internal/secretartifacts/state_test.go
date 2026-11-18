package secretartifacts

import (
	"os"
	"path/filepath"
	"testing"
)

// The ownership-state writer refuses a symlinked overlay root and a symlinked
// state file, but it must not walk above the root. On macOS every temporary
// path lives under /tmp or /var, which are symlinks onto /private, so walking
// upward refused every write in a temp tree and broke `secrets sync` outright.
func TestWriteOwnershipStateAtomicSymlinkGuards(t *testing.T) {
	state := OwnershipState{Version: OwnershipStateVersion, Artifacts: []OwnershipArtifact{{
		Path:   "services/loki/secret.yaml",
		Owners: []string{"loki"},
		Hash:   HashBytes([]byte("material")),
	}}}

	t.Run("symlinked ancestor of the root is allowed", func(t *testing.T) {
		base := t.TempDir()
		linkRoot := filepath.Join(base, "link")
		realRoot := filepath.Join(base, "real")
		if err := os.MkdirAll(realRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realRoot, linkRoot); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		// overlay is reached through a symlinked component above the root.
		overlay := filepath.Join(linkRoot, "applications", "overlays", "c1")
		if err := WriteOwnershipStateAtomic(overlay, state); err != nil {
			t.Fatalf("write through symlinked ancestor: %v", err)
		}
		written := filepath.Join(realRoot, "applications", "overlays", "c1", OwnershipStateFilename)
		if _, err := os.Stat(written); err != nil {
			t.Fatalf("state not written to resolved path: %v", err)
		}
	})

	t.Run("symlinked root is refused", func(t *testing.T) {
		base := t.TempDir()
		realRoot := filepath.Join(base, "real")
		linkRoot := filepath.Join(base, "link")
		if err := os.MkdirAll(realRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realRoot, linkRoot); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if err := WriteOwnershipStateAtomic(linkRoot, state); err == nil {
			t.Fatal("expected refusal for symlinked root")
		}
	})

	t.Run("symlinked state file is refused", func(t *testing.T) {
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "outside.json")
		if err := os.WriteFile(outside, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, OwnershipStateFilename)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if err := WriteOwnershipStateAtomic(root, state); err == nil {
			t.Fatal("expected refusal for symlinked state file")
		}
		if _, err := os.Stat(outside); err != nil {
			t.Fatalf("symlink target was replaced: %v", err)
		}
	})

	t.Run("path escaping the root is refused", func(t *testing.T) {
		base := t.TempDir()
		root := filepath.Join(base, "root")
		target := filepath.Join(base, OwnershipStateFilename)
		if err := rejectSymlinkPath(root, target, true); err == nil {
			t.Fatal("expected refusal for path escaping root")
		}
	})
}
