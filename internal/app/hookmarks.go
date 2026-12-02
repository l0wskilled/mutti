package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"

	"github.com/l0wskilled/mutti/internal/engine"
	"github.com/l0wskilled/mutti/internal/project"
)

// RoleHook marks a hook with when-changed as done for one state of its files.
const RoleHook = "hook"

// labelHook names the hook a marker belongs to, e.g. "post-up-0".
const labelHook = "mutti.hook"

func hookKey(kind string, i int) string { return fmt.Sprintf("%s-%d", kind, i) }

// hookMarker returns the volume that marks hook i as done for the current state of the hook and
// its when-changed files, or "" for a hook that runs every time.
func (a *App) hookMarker(ctx context.Context, inst *Instance, kind string, i int, h project.Hook) (string, error) {
	if len(h.WhenChanged) == 0 {
		return "", nil
	}
	var ignored []string
	if inst.GitDir != "" {
		var err error
		if ignored, err = a.Git.IgnoredDirs(ctx, inst.Root); err != nil {
			return "", fmt.Errorf("%s hook %d: %w", kind, i+1, err)
		}
	}
	sum := sha256.New()
	hook, _ := json.Marshal(h) // a Hook holds strings only
	sum.Write(hook)
	root, err := os.OpenRoot(inst.Root)
	if err != nil {
		return "", fmt.Errorf("%s hook %d: %w", kind, i+1, err)
	}
	defer func() { _ = root.Close() }()
	for _, file := range globFiles(root.FS(), h.WhenChanged, ignored) {
		state := fileState(root.FS(), file)
		fmt.Fprintf(sum, "\x00%s\x00%d\x00", file, len(state))
		sum.Write(state)
	}
	return "mutti-hook-" + inst.Name + "-" + hookKey(kind, i) + "-" + hex.EncodeToString(sum.Sum(nil))[:16], nil
}

// fileState returns what a change of file changes: the content of a file, the target of a symlink.
// A file mutti may not read, such as one a container wrote, counts by its name alone.
func fileState(fsys fs.FS, file string) []byte {
	if target, err := fs.ReadLink(fsys, file); err == nil {
		return []byte("symlink:" + target)
	}
	content, _ := fs.ReadFile(fsys, file)
	return content
}

// markHook records a hook as done: the new marker replaces the hook's older ones.
func (a *App) markHook(ctx context.Context, inst *Instance, marker, key string) error {
	old, err := a.Engine.ListVolumes(ctx, engine.LabelInstance+"="+inst.Name, engine.LabelRole+"="+RoleHook, labelHook+"="+key)
	if err != nil {
		return engineErr(err)
	}
	if err := a.removeVolumes(ctx, old); err != nil {
		return err
	}
	labels := a.labels(inst, RoleHook)
	labels[labelHook] = key
	if _, err := a.Engine.CreateVolume(ctx, marker, labels); err != nil {
		return engineErr(err)
	}
	return nil
}

// removeHookMarkers forgets which hooks ran, so they run on the next up.
func (a *App) removeHookMarkers(ctx context.Context, instance string) error {
	markers, err := a.Engine.ListVolumes(ctx, engine.LabelInstance+"="+instance, engine.LabelRole+"="+RoleHook)
	if err != nil {
		return engineErr(err)
	}
	return a.removeVolumes(ctx, markers)
}
