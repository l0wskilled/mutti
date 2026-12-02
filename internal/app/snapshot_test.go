package app

import (
	"slices"
	"testing"
	"time"

	"github.com/l0wskilled/mutti/internal/engine"
)

func snapshotVolumes(t *testing.T, h *harness) []string {
	t.Helper()
	vols, err := h.eng.ListVolumes(ctx, engine.LabelRole+"="+RoleSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	return volumeNames(vols)
}

func TestSnapshotSaveListRestoreRemove(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, cloneModel())
	h.app.Now = func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) }
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	// A volume with an explicit name is shared by all instances and is no part of a snapshot.
	_, _ = h.eng.CreateVolume(ctx, "shared-cache", map[string]string{engine.LabelComposeProject: "shop", labelComposeVolume: "cache"})

	snap, err := h.app.SnapshotSave(ctx, root, "seeded")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Name != "seeded" || !slices.Equal(snap.Volumes, []string{"data"}) || !snap.Created.Equal(h.app.Now()) {
		t.Fatalf("snapshot %+v", snap)
	}
	runs := h.eng.Runs()
	if len(runs) != 1 || runs[0].Mounts[0].Source != "shop_data" || runs[0].Mounts[1].Source != "mutti-snapshot_shop_seeded_data" {
		t.Fatalf("copy %+v", runs)
	}
	cs, _ := h.eng.ListContainers(ctx, engine.LabelComposeProject+"=shop")
	for _, c := range cs {
		if c.State != "running" {
			t.Fatalf("left %s %s", c.Name, c.State)
		}
	}

	// Saving under a taken name replaces that snapshot.
	if _, err := h.app.SnapshotSave(ctx, root, "seeded"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.SnapshotSave(ctx, root, "other"); err != nil {
		t.Fatal(err)
	}
	list, err := h.app.Snapshots(ctx, root)
	if err != nil || len(list) != 2 || list[0].Name != "other" || list[1].Name != "seeded" {
		t.Fatalf("list %+v %v", list, err)
	}

	h.compose.Runs = nil
	res, err := h.app.SnapshotRestore(ctx, root, "seeded", UpOptions{})
	if err != nil || res.Instance.Name != "shop" || res.Bootstrapped {
		t.Fatalf("restore %+v %v", res, err)
	}
	if runs := h.eng.Runs(); runs[len(runs)-1].Mounts[0].Source != "mutti-snapshot_shop_seeded_data" || runs[len(runs)-1].Mounts[1].Source != "shop_data" {
		t.Fatalf("restore copy %+v", runs[len(runs)-1])
	}
	if v, ok, _ := h.eng.InspectVolume(ctx, "shop_data"); !ok || v.Labels[engine.LabelComposeProject] != "shop" || v.Labels[labelComposeVolume] != "data" {
		t.Fatalf("restored volume %+v", v)
	}
	if _, ok, _ := h.eng.InspectVolume(ctx, "shared-cache"); !ok {
		t.Fatal("restore removed a shared volume")
	}
	if len(h.compose.RunsWith("down")) != 1 || len(h.compose.RunsWith("up")) != 1 {
		t.Fatalf("restore runs %v", h.compose.Runs)
	}

	if err := h.app.SnapshotRemove(ctx, root, "other"); err != nil {
		t.Fatal(err)
	}
	if got := snapshotVolumes(t, h); !slices.Equal(got, []string{"mutti-snapshot_shop_seeded_data"}) {
		t.Fatalf("after remove %v", got)
	}
	if _, err := h.app.Destroy(ctx, root); err != nil {
		t.Fatal(err)
	}
	if got := snapshotVolumes(t, h); len(got) != 0 {
		t.Fatalf("after destroy %v", got)
	}
}

func TestSnapshotFailures(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, cloneModel())
	if _, err := h.app.SnapshotSave(ctx, root, "x"); appErrCode(err) != CodeNoData {
		t.Errorf("save without data: %v", err)
	}
	if _, err := h.app.SnapshotSave(ctx, root, "Not Valid"); appErrCode(err) != CodeInvalidName {
		t.Errorf("bad name: %v", err)
	}
	if _, err := h.app.SnapshotRestore(ctx, root, "nope", UpOptions{}); appErrCode(err) != CodeNoSnapshot {
		t.Errorf("restore unknown: %v", err)
	}
	if err := h.app.SnapshotRemove(ctx, root, "nope"); appErrCode(err) != CodeNoSnapshot {
		t.Errorf("remove unknown: %v", err)
	}
	for _, method := range []string{"ListVolumes", "RunContainer", "CreateVolume", "RemoveVolume", "PauseContainer"} {
		t.Run(method, func(t *testing.T) {
			h := newHarness(t, cloneModel())
			if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
				t.Fatal(err)
			}
			if _, err := h.app.SnapshotSave(ctx, root, "base"); err != nil {
				t.Fatal(err)
			}
			h.eng.FailOn = map[string]error{method: engine.ErrUnavailable}
			_, save := h.app.SnapshotSave(ctx, root, "base")
			_, restore := h.app.SnapshotRestore(ctx, root, "base", UpOptions{})
			if save == nil || restore == nil && method != "PauseContainer" {
				t.Errorf("save: %v, restore: %v", save, restore)
			}
		})
	}
	saved := func(t *testing.T) *harness {
		h := newHarness(t, cloneModel())
		if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
			t.Fatal(err)
		}
		if _, err := h.app.SnapshotSave(ctx, root, "base"); err != nil {
			t.Fatal(err)
		}
		return h
	}
	t.Run("listing a snapshot fails", func(t *testing.T) {
		h := saved(t)
		h.app.Engine = volumesFail{Engine: h.eng, method: "ListVolumes", about: RoleSnapshot}
		if _, err := h.app.SnapshotSave(ctx, root, "base"); appErrCode(err) != CodeDockerUnavailable {
			t.Errorf("save: %v", err)
		}
		if _, err := h.app.Snapshots(ctx, root); appErrCode(err) != CodeDockerUnavailable {
			t.Errorf("list: %v", err)
		}
		if err := h.app.SnapshotRemove(ctx, root, "base"); appErrCode(err) != CodeDockerUnavailable {
			t.Errorf("remove: %v", err)
		}
		if _, err := h.app.Destroy(ctx, root); appErrCode(err) != CodeDockerUnavailable {
			t.Errorf("destroy: %v", err)
		}
	})
	t.Run("restore fails", func(t *testing.T) {
		for name, setup := range map[string]func(h *harness){
			"down": func(h *harness) {
				h.compose.Exit = func(args []string) int {
					if slices.Contains(args, "down") {
						return 1
					}
					return 0
				}
			},
			"own volumes": func(h *harness) {
				h.app.Engine = volumesFail{Engine: h.eng, method: "ListVolumes", about: engine.LabelComposeProject}
			},
			"hook markers": func(h *harness) { h.app.Engine = volumesFail{Engine: h.eng, method: "ListVolumes", about: RoleHook} },
		} {
			h := saved(t)
			setup(h)
			if _, err := h.app.SnapshotRestore(ctx, root, "base", UpOptions{}); err == nil {
				t.Errorf("%s: want error", name)
			}
		}
	})
	t.Run("copy fails", func(t *testing.T) {
		h := newHarness(t, cloneModel())
		if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
			t.Fatal(err)
		}
		h.eng.RunExit = 1
		if _, err := h.app.SnapshotSave(ctx, root, "base"); appErrCode(err) != CodeNoData {
			t.Fatal(err)
		}
	})
	t.Run("run instance", func(t *testing.T) {
		h := newHarness(t, cloneModel())
		h.app.Host.Getenv = env{"MUTTI_RUN_ID": "r1", "MUTTI_INSTANCE": "shop-run-r1"}.get
		if _, err := h.app.SnapshotSave(ctx, root, "x"); appErrCode(err) != CodeRunInstance {
			t.Errorf("save: %v", err)
		}
		if _, err := h.app.SnapshotRestore(ctx, root, "x", UpOptions{}); appErrCode(err) != CodeRunInstance {
			t.Errorf("restore: %v", err)
		}
	})
	if _, err := h.app.SnapshotSave(ctx, t.TempDir(), "x"); appErrCode(err) != CodeNoComposeFile {
		t.Errorf("save outside a project: %v", err)
	}
	if _, err := h.app.Snapshots(ctx, t.TempDir()); appErrCode(err) != CodeNoComposeFile {
		t.Errorf("list outside a project: %v", err)
	}
	if err := h.app.SnapshotRemove(ctx, t.TempDir(), "x"); appErrCode(err) != CodeNoComposeFile {
		t.Errorf("remove outside a project: %v", err)
	}
	if _, err := h.app.SnapshotRestore(ctx, t.TempDir(), "x", UpOptions{}); appErrCode(err) != CodeNoComposeFile {
		t.Errorf("restore outside a project: %v", err)
	}
}
