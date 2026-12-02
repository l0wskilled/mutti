package app

import (
	"io/fs"
	"path"
	"path/filepath"
	"slices"

	"github.com/bmatcuk/doublestar/v4"
)

// globWalk calls fn for each match of pattern below the root of fsys, "/"-separated and sorted;
// "**" matches any number of directories. For a matched directory, fn says whether to look for
// more matches below it. Symlinks below the root are not followed. Patterns are checked by
// ParseConfig.
func globWalk(fsys fs.FS, pattern string, fn func(match string, d fs.DirEntry) (descend bool)) {
	_ = doublestar.GlobWalk(fsys, path.Clean(filepath.ToSlash(pattern)), func(match string, d fs.DirEntry) error {
		if !fn(match, d) && d.IsDir() {
			return doublestar.SkipDir
		}
		return nil
	}, doublestar.WithNoFollow())
}

// globFiles returns the regular files and symlinks the patterns match, a matched directory with
// every one below it, sorted and once each. Symlinks are not followed; unreadable directories
// count as empty, and so do the skipped ones and .git unless a pattern names them.
func globFiles(fsys fs.FS, patterns, skip []string) []string {
	fsys = skipDirs{FS: fsys, skip: skip}
	var files []string
	for _, pattern := range patterns {
		globWalk(fsys, pattern, func(match string, d fs.DirEntry) bool {
			if !d.IsDir() {
				if fileOrSymlink(d) {
					files = append(files, match)
				}
				return false
			}
			_ = fs.WalkDir(fsys, match, func(p string, d fs.DirEntry, err error) error {
				if err == nil && fileOrSymlink(d) {
					files = append(files, p)
				}
				return nil
			})
			return false // walked already
		})
	}
	slices.Sort(files)
	return slices.Compact(files)
}

// skipDirs hides directories from listings, so globs and walks do not enter them; a path through
// them still opens.
type skipDirs struct {
	fs.FS
	skip []string
}

func (s skipDirs) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(s.FS, name)
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
		return e.IsDir() && (e.Name() == ".git" || slices.Contains(s.skip, path.Join(name, e.Name())))
	}), err
}

func fileOrSymlink(d fs.DirEntry) bool { return d.Type().IsRegular() || d.Type()&fs.ModeSymlink != 0 }

func (s skipDirs) Stat(name string) (fs.FileInfo, error) { return fs.Stat(s.FS, name) }
