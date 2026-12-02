//go:build unix

package app

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/l0wskilled/mutti/internal/project"
)

func TestWhenChangedStaysInTheWorktreeAndSkipsWhatItCannotRead(t *testing.T) {
	root := newRepo(t, "shop")
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "x.sql"), "outside")
	writeFile(t, filepath.Join(root, "db", "v1.sql"), "1")
	writeFile(t, filepath.Join(root, "db", "secret.sql"), "s")
	for link, target := range map[string]string{"loop": "..", "out": outside} {
		if err := os.Symlink(target, filepath.Join(root, "db", link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(root, "db", "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "db", "secret.sql"), 0); err != nil {
		t.Fatal(err)
	}
	if got := globFiles(os.DirFS(root), []string{"**/HEAD", ".git/HEA?"}, nil); !slices.Equal(got, []string{".git/HEAD"}) {
		t.Fatalf("only a pattern naming .git enters it: %v", got)
	}
	h := newHarness(t, webModel())
	inst := &Instance{Name: "shop", Root: root}
	hook := project.Hook{Service: "web", Run: "migrate", WhenChanged: []string{"**/*.sql", "db"}}
	for _, patterns := range [][]string{hook.WhenChanged, {"db/**"}, {"db/*"}} {
		if got := globFiles(os.DirFS(root), patterns, nil); !slices.Equal(got, []string{"db/loop", "db/out", "db/secret.sql", "db/v1.sql"}) {
			t.Fatalf("%v: files %v", patterns, got)
		}
	}
	before, err := h.app.hookMarker(ctx, inst, "post-up", 0, hook)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(outside, "x.sql"), "changed outside")
	if after, err := h.app.hookMarker(ctx, inst, "post-up", 0, hook); err != nil || after != before {
		t.Fatalf("a file outside the worktree changed the marker: %v", err)
	}
}
