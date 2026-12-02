package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// readDirs records which directories were listed.
type readDirs struct {
	fs.FS
	read []string
}

func (r *readDirs) ReadDir(name string) ([]fs.DirEntry, error) {
	r.read = append(r.read, name)
	return fs.ReadDir(r.FS, name)
}

func TestGlobFilesListsEachDirectoryOnce(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"a/1", "a/b/2", "a/b/c/3", "a/b/c/d/4"} {
		writeFile(t, filepath.Join(root, f), f)
	}
	fsys := &readDirs{FS: os.DirFS(root)}
	got := globFiles(fsys, []string{"a/**"}, nil)
	if !slices.Equal(got, []string{"a/1", "a/b/2", "a/b/c/3", "a/b/c/d/4"}) {
		t.Fatalf("files %v", got)
	}
	slices.Sort(fsys.read)
	if !slices.Equal(fsys.read, slices.Compact(slices.Clone(fsys.read))) {
		t.Fatalf("listed some directories more than once: %v", fsys.read)
	}
}
