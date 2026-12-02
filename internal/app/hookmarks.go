package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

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
func hookMarker(inst *Instance, kind string, i int, h project.Hook) (string, error) {
	if len(h.WhenChanged) == 0 {
		return "", nil
	}
	sum := sha256.New()
	hook, _ := json.Marshal(h) // a Hook holds strings only
	sum.Write(hook)
	for _, pattern := range h.WhenChanged {
		paths, _ := filepath.Glob(filepath.Join(inst.Root, pattern)) // patterns are checked by ParseConfig
		slices.Sort(paths)
		for _, path := range paths {
			content, err := os.ReadFile(path)
			if err != nil {
				return "", fmt.Errorf("%s hook %d: %w", kind, i+1, err)
			}
			fmt.Fprintf(sum, "\x00%s\x00%d\x00", path, len(content))
			sum.Write(content)
		}
	}
	return "mutti-hook-" + inst.Name + "-" + hookKey(kind, i) + "-" + hex.EncodeToString(sum.Sum(nil))[:16], nil
}

// markHook records a hook as done: the new marker replaces the hook's older ones.
func (a *App) markHook(ctx context.Context, inst *Instance, marker, key string) error {
	old, err := a.Engine.ListVolumes(ctx, engine.LabelInstance+"="+inst.Name, engine.LabelRole+"="+RoleHook, labelHook+"="+key)
	if err != nil {
		return engineErr(err)
	}
	for _, v := range old {
		if err := a.Engine.RemoveVolume(ctx, v.Name); err != nil {
			return engineErr(err)
		}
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
	for _, v := range markers {
		if err := a.Engine.RemoveVolume(ctx, v.Name); err != nil {
			return engineErr(err)
		}
	}
	return nil
}
