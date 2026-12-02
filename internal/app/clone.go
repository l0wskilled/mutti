package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/l0wskilled/mutti/internal/engine"
	"github.com/l0wskilled/mutti/internal/gitdir"
)

// HelperImage runs mutti's one-off jobs, such as copying volumes. Pinned by digest.
const HelperImage = "busybox:1.37@sha256:bdf57e528e45e4433820e045b29b4597825a1c9e38353532d90a01445013f82e"

// Compose's label naming the volume within its project.
const labelComposeVolume = "com.docker.compose.volume"

// CodeNoData means the instance to copy data from has none.
const CodeNoData = "no-data"

// sourceRoot finds the worktree to copy data from: "main", a worktree name, an instance name as
// mutti list shows it, or a path.
func (a *App) sourceRoot(ctx context.Context, dir string, info gitdir.Info, from string) string {
	if from == "main" {
		return info.MainRoot()
	}
	if filepath.IsAbs(from) {
		return from
	}
	if _, err := os.Stat(filepath.Join(dir, from)); err == nil {
		return filepath.Join(dir, from)
	}
	path := a.worktreePath(info, from)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if list, err := a.List(ctx); err == nil {
		for _, s := range list {
			if s.Name == from && s.Path != "" {
				return s.Path
			}
		}
	}
	return path
}

// cloneVolumes copies every named volume of src into the matching volume of dst, as Compose
// will name it. src's containers are paused meanwhile, so the copy is consistent the way a
// sudden power loss is: databases recover from it. It returns the copied volumes' names
// within the project.
func (a *App) cloneVolumes(ctx context.Context, src, dst *Instance) ([]string, error) {
	volumes, err := a.ownVolumes(ctx, src.Name)
	if err != nil {
		return nil, err
	}
	if len(volumes) == 0 {
		return nil, &Error{Code: CodeNoData, Message: src.Name + " has no data to copy", Hint: "start it once with mutti up"}
	}
	resume, err := a.pause(ctx, src.Name)
	defer resume()
	if err != nil {
		return nil, err
	}
	var copied []string
	for _, v := range volumes {
		logical := v.Labels[labelComposeVolume]
		if err := a.copyVolume(ctx, v.Name, dst.Name+"_"+logical, dst.Name, composeVolumeLabels(dst.Name, logical)); err != nil {
			return nil, err
		}
		copied = append(copied, logical)
	}
	return copied, nil
}

// ownVolumes returns the instance's named volumes. Volumes named explicitly in the Compose file
// are left out: every instance shares them anyway.
func (a *App) ownVolumes(ctx context.Context, instance string) ([]engine.Volume, error) {
	volumes, err := a.Engine.ListVolumes(ctx, engine.LabelComposeProject+"="+instance)
	if err != nil {
		return nil, engineErr(err)
	}
	return slices.DeleteFunc(volumes, func(v engine.Volume) bool {
		return v.Name != instance+"_"+v.Labels[labelComposeVolume]
	}), nil
}

// composeVolumeLabels are the labels Compose gives a volume of its project.
func composeVolumeLabels(instance, logical string) map[string]string {
	return map[string]string{engine.LabelComposeProject: instance, labelComposeVolume: logical}
}

// pause pauses the instance's running containers; resume, always to be called, unpauses them.
func (a *App) pause(ctx context.Context, instance string) (resume func(), err error) {
	var paused []string
	resume = func() {
		for _, id := range paused {
			_ = a.Engine.UnpauseContainer(context.WithoutCancel(ctx), id)
		}
	}
	containers, err := a.Engine.ListContainers(ctx, engine.LabelComposeProject+"="+instance)
	if err != nil {
		return resume, engineErr(err)
	}
	for _, c := range containers {
		// mutti itself may run in one of them (a dev container); paused, it would wait forever.
		if c.State != "running" || a.isSelf(c.ID) {
			continue
		}
		if err := a.Engine.PauseContainer(ctx, c.ID); err != nil {
			return resume, engineErr(err)
		}
		paused = append(paused, c.ID)
	}
	return resume, nil
}

// copyVolume copies the content of volume from into a new volume to with the given labels.
func (a *App) copyVolume(ctx context.Context, from, to, instance string, labels map[string]string) error {
	if err := a.ensureImage(ctx, HelperImage); err != nil {
		return err
	}
	if _, err := a.Engine.CreateVolume(ctx, to, labels); err != nil {
		return engineErr(err)
	}
	code, err := a.Engine.RunContainer(ctx, engine.ContainerSpec{
		Image:  HelperImage,
		Cmd:    []string{"cp", "-a", "/from/.", "/to/"},
		Labels: map[string]string{engine.LabelSchema: engine.SchemaVersion, engine.LabelInstance: instance, engine.LabelRole: "clone"},
		Mounts: []engine.Mount{
			{Source: from, Target: "/from", ReadOnly: true, Volume: true},
			{Source: to, Target: "/to", Volume: true},
		},
	})
	if err != nil {
		return engineErr(err)
	}
	if code != 0 {
		return &Error{Code: CodeNoData, Message: fmt.Sprintf("copying volume %s failed with exit code %d", from, code)}
	}
	return nil
}

// ensureImage pulls an image unless it is there.
func (a *App) ensureImage(ctx context.Context, ref string) error {
	ok, err := a.Engine.ImageExists(ctx, ref)
	if err != nil {
		return engineErr(err)
	}
	if !ok {
		return engineErr(a.Engine.PullImage(ctx, ref))
	}
	return nil
}

// isSelf reports whether id is the container mutti runs in. Docker ids come full or shortened.
func (a *App) isSelf(id string) bool {
	self := a.Host.ContainerID
	return self != "" && id != "" && (strings.HasPrefix(id, self) || strings.HasPrefix(self, id))
}
