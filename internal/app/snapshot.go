package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/l0wskilled/mutti/internal/engine"
	"github.com/l0wskilled/mutti/internal/identity"
)

// RoleSnapshot marks a volume holding a copy of one of an instance's volumes.
const RoleSnapshot = "snapshot"

// CodeNoSnapshot means the instance has no snapshot of that name.
const CodeNoSnapshot = "no-snapshot"

// Labels of a snapshot volume: the snapshot it belongs to and when that was taken.
const (
	labelSnapshot        = "mutti.snapshot"
	labelSnapshotCreated = "mutti.snapshot.created"
)

// Snapshot is a saved copy of an instance's data.
type Snapshot struct {
	Name    string    `json:"name"`
	Volumes []string  `json:"volumes"` // names within the project, like "db"
	Created time.Time `json:"created"`
}

// snapshotVolume names the copy of a volume; "_" cannot occur in instance or snapshot names.
func snapshotVolume(instance, snapshot, logical string) string {
	return "mutti-snapshot_" + instance + "_" + snapshot + "_" + logical
}

// SnapshotSave copies the data of dir's instance into a snapshot, replacing one of the same
// name. Its containers are paused meanwhile, as for worktree add --data-from.
func (a *App) SnapshotSave(ctx context.Context, dir, name string) (*Snapshot, error) {
	if !identity.Valid(name) {
		return nil, &Error{Code: CodeInvalidName, Message: fmt.Sprintf("%q is not a valid snapshot name", name), Hint: "use lower case letters, digits and '-'"}
	}
	inst, err := a.Resolve(ctx, dir)
	if err != nil {
		return nil, err
	}
	if err := refuseRun(inst, "snapshot"); err != nil {
		return nil, err
	}
	volumes, err := a.ownVolumes(ctx, inst.Name)
	if err != nil {
		return nil, err
	}
	if len(volumes) == 0 {
		return nil, &Error{Code: CodeNoData, Message: inst.Name + " has no data to save", Hint: "start it once with mutti up"}
	}
	if err := a.removeSnapshot(ctx, inst.Name, name); err != nil {
		return nil, err
	}
	resume, err := a.pause(ctx, inst.Name)
	defer resume()
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{Name: name, Created: a.Now().UTC()}
	for _, v := range volumes {
		logical := v.Labels[labelComposeVolume]
		labels := a.labels(inst, RoleSnapshot)
		labels[labelSnapshot], labels[labelSnapshotCreated], labels[labelComposeVolume] = name, snap.Created.Format(time.RFC3339), logical
		if err := a.copyVolume(ctx, v.Name, snapshotVolume(inst.Name, name, logical), inst.Name, labels); err != nil {
			return nil, err
		}
		snap.Volumes = append(snap.Volumes, logical)
	}
	return snap, nil
}

// Snapshots lists the snapshots of dir's instance by name.
func (a *App) Snapshots(ctx context.Context, dir string) ([]Snapshot, error) {
	inst, err := a.Resolve(ctx, dir)
	if err != nil {
		return nil, err
	}
	volumes, err := a.snapshotVolumes(ctx, inst.Name, "")
	if err != nil {
		return nil, err
	}
	byName := map[string]*Snapshot{}
	for _, v := range volumes {
		name := v.Labels[labelSnapshot]
		if byName[name] == nil {
			created, _ := time.Parse(time.RFC3339, v.Labels[labelSnapshotCreated]) // written by SnapshotSave
			byName[name] = &Snapshot{Name: name, Created: created}
		}
		byName[name].Volumes = append(byName[name].Volumes, v.Labels[labelComposeVolume])
	}
	list := make([]Snapshot, 0, len(byName))
	for _, s := range byName {
		slices.Sort(s.Volumes)
		list = append(list, *s)
	}
	slices.SortFunc(list, func(x, y Snapshot) int { return cmp.Compare(x.Name, y.Name) })
	return list, nil
}

// SnapshotRestore replaces the data of dir's instance with a snapshot and starts it again. The
// bootstrap does not run again; post-up hooks with when-changed do.
func (a *App) SnapshotRestore(ctx context.Context, dir, name string, opts UpOptions) (*UpResult, error) {
	inst, spec, err := a.resolvePrepared(ctx, dir, opts.Selection)
	if err != nil {
		return nil, err
	}
	if err := refuseRun(inst, "snapshot restore"); err != nil {
		return nil, err
	}
	snapshot, err := a.snapshotVolumes(ctx, inst.Name, name)
	if err != nil {
		return nil, err
	}
	if len(snapshot) == 0 {
		return nil, noSnapshot(inst, name)
	}
	if opts.empty() {
		opts.Selection = a.lastSelection(inst)
	}
	a.runPreDown(ctx, inst, spec)
	if err := a.compose(ctx, everyProfile(spec), "down", "--remove-orphans"); err != nil {
		return nil, err
	}
	current, err := a.ownVolumes(ctx, inst.Name)
	if err != nil {
		return nil, err
	}
	for _, v := range current {
		if err := a.Engine.RemoveVolume(ctx, v.Name); err != nil {
			return nil, engineErr(err)
		}
	}
	for _, v := range snapshot {
		logical := v.Labels[labelComposeVolume]
		if err := a.copyVolume(ctx, v.Name, inst.Name+"_"+logical, inst.Name, composeVolumeLabels(inst.Name, logical)); err != nil {
			return nil, err
		}
	}
	if err := a.removeHookMarkers(ctx, inst.Name); err != nil {
		return nil, err
	}
	return a.Up(ctx, dir, opts)
}

// SnapshotRemove deletes a snapshot of dir's instance.
func (a *App) SnapshotRemove(ctx context.Context, dir, name string) error {
	inst, err := a.Resolve(ctx, dir)
	if err != nil {
		return err
	}
	volumes, err := a.snapshotVolumes(ctx, inst.Name, name)
	if err != nil {
		return err
	}
	if len(volumes) == 0 {
		return noSnapshot(inst, name)
	}
	return a.removeVolumes(ctx, volumes)
}

func noSnapshot(inst *Instance, name string) error {
	return &Error{Code: CodeNoSnapshot, Message: fmt.Sprintf("%s has no snapshot %q", inst.Name, name), Hint: "see its snapshots with: mutti snapshot list"}
}

// snapshotVolumes returns the volumes of the instance's snapshot name, or of all its snapshots
// for "".
func (a *App) snapshotVolumes(ctx context.Context, instance, name string) ([]engine.Volume, error) {
	filters := []string{engine.LabelInstance + "=" + instance, engine.LabelRole + "=" + RoleSnapshot}
	if name != "" {
		filters = append(filters, labelSnapshot+"="+name)
	}
	volumes, err := a.Engine.ListVolumes(ctx, filters...)
	if err != nil {
		return nil, engineErr(err)
	}
	return volumes, nil
}

func (a *App) removeSnapshot(ctx context.Context, instance, name string) error {
	volumes, err := a.snapshotVolumes(ctx, instance, name)
	if err != nil {
		return err
	}
	return a.removeVolumes(ctx, volumes)
}

func (a *App) removeVolumes(ctx context.Context, volumes []engine.Volume) error {
	for _, v := range volumes {
		if err := a.Engine.RemoveVolume(ctx, v.Name); err != nil {
			return engineErr(err)
		}
	}
	return nil
}
