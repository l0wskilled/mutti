package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/l0wskilled/mutti/internal/compose"
	"github.com/l0wskilled/mutti/internal/compose/composetest"
	"github.com/l0wskilled/mutti/internal/engine"
	"github.com/l0wskilled/mutti/internal/gitdir"
	"github.com/l0wskilled/mutti/internal/project"
)

func hookModel() *compose.Model {
	m := webModel()
	m.XMutti = []byte(`{"hooks":{
		"bootstrap":[{"service":"worker","run":"seed"}],
		"post-up":[{"service":"web","run":"warm","user":"service"}],
		"pre-down":[{"service":"web","run":"flush","user":"root"}]}}`)
	return m
}

func TestUpRunsComposeAndHooks(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel())

	res, err := h.app.Up(ctx, root, UpOptions{Build: true, Selection: Selection{Profiles: []string{"tools"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Bootstrapped || res.Instance.Name != "shop" {
		t.Fatalf("result %+v", res)
	}

	override := filepath.Join(root, ".mutti", "local", "compose.yml")
	content, err := os.ReadFile(override)
	if err != nil || !strings.Contains(string(content), `"web":`) {
		t.Fatalf("override: %q %v", content, err)
	}
	if fi, _ := os.Stat(override); fi.Mode().Perm() != 0o600 {
		t.Errorf("override mode %v", fi.Mode())
	}

	env := []string{
		"--env", "MUTTI_INSTANCE=shop", "--env", "MUTTI_PROJECT=shop", "--env", "MUTTI_WORKTREE=shop",
		"--env", "MUTTI_HOST_PATH=" + root, "--env", "MUTTI_HOSTNAME=shop.localhost", "--env", "MUTTI_ROUTER=mutti-router", "--env", "MUTTI_UID=1000", "--env", "MUTTI_GID=1001",
		"--env", "MUTTI_DOCKER_SOCKET=/var/run/docker.sock", "--env", "MUTTI_GIT_COMMON_DIR=" + filepath.Join(root, ".git"),
	}
	want := [][]string{
		{"up", "--detach", "--wait", "--remove-orphans", "--build"},
		append(append([]string{"exec", "-T", "--user", "1000:1001", "--env", "HOME=/tmp"}, env...), "worker", "sh", "-c", "seed"),
		append(append([]string{"exec", "-T"}, env...), "web", "sh", "-c", "warm"),
	}
	if diff := cmp.Diff(want, h.compose.Runs); diff != "" {
		t.Fatalf("runs (-want +got):\n%s", diff)
	}
	upSpec := h.compose.Specs[len(h.compose.Specs)-3]
	if !slices.Equal(upSpec.Files, []string{filepath.Join(root, "compose.yml"), override}) || !slices.Equal(upSpec.Profiles, []string{"tools"}) {
		t.Errorf("up spec %+v", upSpec)
	}

	// Second up: no bootstrap, post-up again.
	h.compose.Runs = nil
	res, err = h.app.Up(ctx, root, UpOptions{})
	if err != nil || res.Bootstrapped {
		t.Fatalf("second up: %+v %v", res, err)
	}
	if len(h.compose.RunsWith("exec")) != 1 {
		t.Fatalf("second up runs %v", h.compose.Runs)
	}
}

func TestUpWritesRoutesAndIngressIntoOverride(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, webModel())
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(filepath.Join(root, ".mutti", "local", "compose.yml"))
	for _, want := range []string{
		`"mutti.instance": "shop"`, `"mutti.hostname": "shop.localhost"`,
		`"mutti.route.hosts": "shop.localhost"`, `"mutti.route.port": "80"`,
		"mutti-ingress: {}", `name: "mutti-shop"`, "external: true",
	} {
		if !strings.Contains(string(content), want) {
			t.Errorf("override lacks %s:\n%s", want, content)
		}
	}
}

func TestUpWithOverlay(t *testing.T) {
	root := newRepo(t, "shop")
	base := webModel()
	base.XMutti = []byte(`{"overlays":{"e2e":["compose.e2e.yml"]}}`)
	withE2E := webModel()
	withE2E.Services["runner"] = compose.Service{Ports: []compose.Port{{Target: 9323}}}
	withE2E.XMutti = base.XMutti

	h := newHarness(t, base)
	h.compose.ConfigFn = func(s compose.Spec) (*compose.Model, error) {
		if len(s.Files) > 1 {
			return withE2E, nil
		}
		return base, nil
	}
	if _, err := h.app.Up(ctx, root, UpOptions{Selection: Selection{Overlays: []string{"e2e"}}}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, ".mutti", "local", "compose+e2e.yml"))
	if err != nil || !strings.Contains(string(content), `"runner":`) {
		t.Fatalf("overlay override: %q %v", content, err)
	}

	if _, err := h.app.Up(ctx, root, UpOptions{Selection: Selection{Overlays: []string{"nope"}}}); appErrCode(err) != CodeUnknownOverlay {
		t.Errorf("unknown overlay: %v", err)
	}

	h.compose.ConfigFn = func(s compose.Spec) (*compose.Model, error) {
		if len(s.Files) > 1 {
			return nil, errors.New("broken overlay")
		}
		return base, nil
	}
	if _, err := h.app.Up(ctx, root, UpOptions{Selection: Selection{Overlays: []string{"e2e"}}}); appErrCode(err) != CodeInvalidConfig {
		t.Errorf("broken overlay: %v", err)
	}
}

func TestUpFailures(t *testing.T) {
	root := newRepo(t, "shop")
	boom := errors.New("boom")

	t.Run("compose too old", func(t *testing.T) {
		h := newHarness(t, webModel())
		h.compose.Ver = compose.MustParseVersion("2.20.0")
		if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeComposeTooOld {
			t.Fatal(err)
		}
	})
	t.Run("resolve fails", func(t *testing.T) {
		h := newHarness(t, webModel())
		if _, err := h.app.Up(ctx, t.TempDir(), UpOptions{}); appErrCode(err) != CodeNoComposeFile {
			t.Fatal(err)
		}
	})
	t.Run("compose up fails", func(t *testing.T) {
		h := newHarness(t, webModel())
		h.compose.Exit = func(args []string) int { return map[string]int{"up": 1}[args[0]] }
		if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeComposeFailed {
			t.Fatal(err)
		}
	})
	t.Run("compose cannot start", func(t *testing.T) {
		h := newHarness(t, webModel())
		h.compose.RunErr = boom
		if _, err := h.app.Up(ctx, root, UpOptions{}); !errors.Is(err, boom) {
			t.Fatal(err)
		}
	})
	t.Run("bootstrap hook fails, no marker", func(t *testing.T) {
		h := newHarness(t, hookModel())
		h.compose.Exit = func(args []string) int {
			if slices.Contains(args, "seed") {
				return 3
			}
			return 0
		}
		_, err := h.app.Up(ctx, root, UpOptions{})
		if appErrCode(err) != CodeHookFailed || !strings.Contains(err.Error(), "bootstrap hook 1 (worker: seed) failed with exit code 3") {
			t.Fatal(err)
		}
		if _, ok, _ := h.eng.InspectVolume(ctx, bootstrapVolume("shop")); ok {
			t.Fatal("marker written after a failed bootstrap")
		}
	})
	t.Run("post-up hook fails", func(t *testing.T) {
		h := newHarness(t, hookModel())
		h.compose.Exit = func(args []string) int {
			if slices.Contains(args, "warm") {
				return 1
			}
			return 0
		}
		if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeHookFailed {
			t.Fatal(err)
		}
	})
	t.Run("hook cannot start", func(t *testing.T) {
		h := newHarness(t, hookModel())
		h.app.Compose = &startFailsAfter{Fake: h.compose, ok: 1, err: boom}
		if _, err := h.app.Up(ctx, root, UpOptions{}); !errors.Is(err, boom) {
			t.Fatal(err)
		}
	})
	t.Run("marker inspect fails", func(t *testing.T) {
		h := newHarness(t, webModel())
		h.eng.FailOn = map[string]error{"InspectVolume": engine.ErrUnavailable}
		if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeDockerUnavailable {
			t.Fatal(err)
		}
	})
	t.Run("marker create fails", func(t *testing.T) {
		h := newHarness(t, webModel())
		creates := 0
		h.eng.OnCall = func(m string) error {
			if m == "CreateVolume" {
				// 1: claim, 2: the project volume the fake up creates, 3: bootstrap marker
				if creates++; creates == 3 {
					return boom
				}
			}
			return nil
		}
		if _, err := h.app.Up(ctx, root, UpOptions{}); !errors.Is(err, boom) {
			t.Fatal(err)
		}
	})
	t.Run("user lookup fails", func(t *testing.T) {
		h := newHarness(t, hookModel())
		h.eng.FailOn = map[string]error{"Info": engine.ErrUnavailable}
		if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeDockerUnavailable {
			t.Fatal(err)
		}
	})
}

// startFailsAfter lets the first ok Runs succeed and fails every later one to start.
type startFailsAfter struct {
	*composetest.Fake
	ok  int
	err error
}

func (s *startFailsAfter) Run(c context.Context, sp compose.Spec, io compose.IO, args ...string) (int, error) {
	if s.ok == 0 {
		return 0, s.err
	}
	s.ok--
	return s.Fake.Run(c, sp, io, args...)
}

func TestPrepareFileErrors(t *testing.T) {
	root := newRepo(t, "shop")

	t.Run(".mutti/local not creatable", func(t *testing.T) {
		h := newHarness(t, webModel())
		inst, err := h.app.Resolve(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		inst.Files.Dir = filepath.Join(t.TempDir(), "file")
		writeFile(t, filepath.Join(inst.Files.Dir, ".mutti", "local"), "")
		if _, err := h.app.prepare(ctx, inst, Selection{}); err == nil {
			t.Fatal("want error")
		}
	})
	t.Run(".mutti/local not ignorable", func(t *testing.T) {
		h := newHarness(t, webModel())
		inst, err := h.app.Resolve(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		inst.CommonDir = filepath.Join(t.TempDir(), "file")
		writeFile(t, inst.CommonDir, "")
		if _, err := h.app.prepare(ctx, inst, Selection{}); err == nil {
			t.Fatal("want error")
		}
	})
	t.Run("override not writable", func(t *testing.T) {
		h := newHarness(t, webModel())
		inst, err := h.app.Resolve(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(overrideFile(inst, nil), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := h.app.prepare(ctx, inst, Selection{}); err == nil {
			t.Fatal("want error")
		}
	})
}

func TestStopDownDestroy(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel())
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.app.Stop(ctx, root, Selection{}); err != nil {
		t.Fatal(err)
	}
	if s := summaryOf(t, h, "shop"); s.Status != StatusStopped {
		t.Fatalf("after stop: %+v", s)
	}

	// pre-down needs a running service: skipped after stop, run after up.
	if _, err := h.app.Down(ctx, root, Selection{}); err != nil || !strings.Contains(h.stderr.String(), "skipping pre-down hook 1: web is not running") {
		t.Fatalf("down after stop: %v %q", err, h.stderr.String())
	}
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	h.compose.Runs = nil
	if _, err := h.app.Down(ctx, root, Selection{}); err != nil {
		t.Fatal(err)
	}
	if r := h.compose.Runs; len(r) != 2 || !slices.Contains(r[0], "flush") || !slices.Equal(r[1], []string{"down", "--remove-orphans"}) {
		t.Fatalf("down runs %v", r)
	}
	if s := summaryOf(t, h, "shop"); s.Status != StatusDown {
		t.Fatalf("after down: %+v", s)
	}
	if vs, _ := h.eng.ListVolumes(ctx, engine.LabelComposeProject+"=shop"); len(vs) != 1 {
		t.Fatalf("down must keep volumes: %v", vs)
	}

	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Destroy(ctx, root); err != nil {
		t.Fatal(err)
	}
	if vs, _ := h.eng.ListVolumes(ctx); len(vs) != 0 {
		t.Fatalf("destroy left volumes: %v", vs)
	}
	if _, err := os.Stat(h.app.Dirs.InstanceDir("shop")); !os.IsNotExist(err) {
		t.Fatal("instance dir left")
	}
	if l, _ := h.app.List(ctx); len(l) != 0 {
		t.Fatalf("still listed: %v", l)
	}
}

func TestPreDownFailureDoesNotBlock(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel())
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	h.compose.Exit = func(args []string) int {
		if slices.Contains(args, "flush") {
			return 1
		}
		return 0
	}
	if _, err := h.app.Down(ctx, root, Selection{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.stderr.String(), "pre-down hook 1 (web: flush) failed with exit code 1 (continuing)") {
		t.Fatalf("stderr %q", h.stderr.String())
	}
}

func TestStopDownDestroyFailures(t *testing.T) {
	root := newRepo(t, "shop")
	cmds := map[string]func(h *harness) error{
		"stop":    func(h *harness) error { _, err := h.app.Stop(ctx, root, Selection{}); return err },
		"restart": func(h *harness) error { _, err := h.app.Restart(ctx, root, Selection{}, "web"); return err },
		"down":    func(h *harness) error { _, err := h.app.Down(ctx, root, Selection{}); return err },
		"destroy": func(h *harness) error { _, err := h.app.Destroy(ctx, root); return err },
	}
	for name, run := range cmds {
		t.Run(name+" compose missing", func(t *testing.T) {
			h := newHarness(t, webModel())
			h.compose.VersionErr = compose.ErrNotInstalled
			if err := run(h); appErrCode(err) != CodeComposeMissing {
				t.Fatal(err)
			}
		})
		t.Run(name+" no project", func(t *testing.T) {
			h := newHarness(t, webModel())
			if err := run(&harness{app: withDir(h.app), compose: h.compose}); err == nil {
				t.Fatal("want error")
			}
		})
		t.Run(name+" compose fails", func(t *testing.T) {
			h := newHarness(t, webModel())
			h.compose.Exit = func(args []string) int {
				if args[0] == "exec" {
					return 0
				}
				return 1
			}
			if err := run(h); appErrCode(err) != CodeComposeFailed {
				t.Fatal(err)
			}
		})
	}
}

// withDir returns a copy of a whose Compose model is unreadable, so Resolve fails.
func withDir(a *App) *App {
	c := *a
	fc := composetest.New(a.Compose.(*composetest.Fake).Eng, nil)
	fc.ConfigFn = func(compose.Spec) (*compose.Model, error) { return nil, errors.New("unreadable") }
	c.Compose = fc
	return &c
}

func TestPurgeFailures(t *testing.T) {
	for _, method := range []string{"ListContainers", "RemoveContainer", "ListNetworks", "RemoveNetwork", "ListVolumes", "RemoveVolume"} {
		t.Run(method, func(t *testing.T) {
			root := newRepo(t, "shop")
			h := newHarness(t, webModel())
			if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
				t.Fatal(err)
			}
			h.eng.FailOn = map[string]error{method: engine.ErrUnavailable}
			if err := h.app.purge(ctx, "shop"); appErrCode(err) != CodeDockerUnavailable {
				t.Fatal(err)
			}
		})
	}
	t.Run("router lock", func(t *testing.T) {
		h := newHarness(t, webModel())
		h.app.Dirs.State = filepath.Join(t.TempDir(), "file")
		writeFile(t, h.app.Dirs.State, "")
		if err := h.app.purge(ctx, "shop"); err == nil {
			t.Fatal("want error")
		}
	})
}

func TestExec(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, webModel())
	h.compose.Exit = func(args []string) int {
		if args[0] == "exec" {
			return 42
		}
		return 0
	}

	code, err := h.app.Exec(ctx, root, "web", []string{"php", "-v"}, ExecOptions{})
	if err != nil || code != 42 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	got := h.compose.Runs[len(h.compose.Runs)-1]
	if !slices.Equal(got[:6], []string{"exec", "-T", "--user", "1000:1001", "--env", "HOME=/tmp"}) || !slices.Equal(got[len(got)-3:], []string{"web", "php", "-v"}) {
		t.Fatalf("args %v", got)
	}

	if _, err := h.app.Exec(ctx, root, "web", []string{"ls"}, ExecOptions{Workdir: "/app", Env: []string{"A=1", "B=2"}}); err != nil {
		t.Fatal(err)
	}
	got = h.compose.Runs[len(h.compose.Runs)-1]
	if !slices.Equal(got[len(got)-8:], []string{"--workdir", "/app", "--env", "A=1", "--env", "B=2", "web", "ls"}) {
		t.Fatalf("workdir/env args %v", got)
	}

	h.app.Host.StdinTTY = true
	if _, err := h.app.Exec(ctx, root, "web", []string{"sh"}, ExecOptions{User: "root"}); err != nil {
		t.Fatal(err)
	}
	got = h.compose.Runs[len(h.compose.Runs)-1]
	if !slices.Equal(got[:3], []string{"exec", "--user", "root"}) {
		t.Fatalf("tty args %v", got)
	}

	h.eng.FailOn = map[string]error{"Info": engine.ErrUnavailable}
	if _, err := h.app.Exec(ctx, root, "web", []string{"sh"}, ExecOptions{}); appErrCode(err) != CodeDockerUnavailable {
		t.Fatalf("info error: %v", err)
	}
	if _, err := h.app.Exec(ctx, t.TempDir(), "web", []string{"sh"}, ExecOptions{}); err == nil {
		t.Fatal("want resolve error")
	}
}

func TestExecSkipsUserMappingWhereDockerMapsItself(t *testing.T) {
	root := newRepo(t, "shop")
	for name, info := range map[string]engine.Info{
		"rootless":       {Rootless: true, ServerVersion: "29", Host: "unix:///run/user/1000/docker.sock"},
		"docker desktop": {OS: "Docker Desktop", ServerVersion: "29", Host: "unix:///x"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, webModel())
			h.eng.SetInfo(info)
			if _, err := h.app.Exec(ctx, root, "web", []string{"id"}, ExecOptions{}); err != nil {
				t.Fatal(err)
			}
			if got := h.compose.Runs[len(h.compose.Runs)-1]; slices.Contains(got, "--user") {
				t.Fatalf("mapped anyway: %v", got)
			}
		})
	}
}

func TestComposePassthrough(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, webModel())
	if _, err := h.app.ComposePassthrough(ctx, root, Selection{}, []string{"ps", "-a"}); err != nil {
		t.Fatal(err)
	}
	if got := h.compose.Runs[len(h.compose.Runs)-1]; !slices.Equal(got, []string{"ps", "-a"}) {
		t.Fatalf("got %v", got)
	}
	if _, err := h.app.ComposePassthrough(ctx, t.TempDir(), Selection{}, []string{"ps"}); err == nil {
		t.Fatal("want error")
	}
}

func summaryOf(t *testing.T, h *harness, name string) Summary {
	t.Helper()
	list, err := h.app.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("%s not listed in %+v", name, list)
	return Summary{}
}

func TestCommandsUseTheLastSelection(t *testing.T) {
	root := newRepo(t, "shop")
	base := webModel()
	base.XMutti = []byte(`{"overlays":{"e2e":["compose.e2e.yml"]}}`)
	h := newHarness(t, base)
	overlay := filepath.Join(root, "compose.e2e.yml")
	writeFile(t, overlay, "services: {}\n")
	lastFiles := func() []string { return h.compose.Specs[len(h.compose.Specs)-1].Files }

	if _, err := h.app.Up(ctx, root, UpOptions{Selection: Selection{Overlays: []string{"e2e"}, Profiles: []string{"tools"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Exec(ctx, root, "web", []string{"true"}, ExecOptions{}); err != nil {
		t.Fatal(err)
	}
	if spec := h.compose.Specs[len(h.compose.Specs)-1]; !slices.Contains(spec.Files, overlay) || !slices.Equal(spec.Profiles, []string{"tools"}) {
		t.Errorf("exec after an up with overlay: %+v", spec)
	}
	// An explicit selection wins.
	if _, err := h.app.ComposePassthrough(ctx, root, Selection{Profiles: []string{"other"}}, []string{"ps"}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(lastFiles(), overlay) {
		t.Errorf("explicit selection ignored: %v", lastFiles())
	}
	// Reset keeps the selection, a plain up drops it.
	if _, err := h.app.Reset(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := h.app.lastSelection(&Instance{Files: project.Files{Dir: root}}); !slices.Equal(got.Overlays, []string{"e2e"}) {
		t.Errorf("after reset: %+v", got)
	}
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Down(ctx, root, Selection{}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(lastFiles(), overlay) {
		t.Errorf("down after a plain up: %v", lastFiles())
	}
}

func TestDamagedSelectionMeansNone(t *testing.T) {
	h := newHarness(t, webModel())
	inst := &Instance{Files: project.Files{Dir: t.TempDir()}}
	writeFile(t, selectionFile(inst), "{nope")
	if got := h.app.lastSelection(inst); !got.empty() {
		t.Fatalf("got %+v", got)
	}
}

func TestUpFailsWhenTheSelectionCannotBeSaved(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, webModel())
	if err := os.MkdirAll(selectionFile(&Instance{Files: project.Files{Dir: root}}), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Up(ctx, root, UpOptions{}); err == nil {
		t.Fatal("want error")
	}
}

func TestUpSomeServices(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel()) // bootstrap in worker, post-up in web

	res, err := h.app.Up(ctx, root, UpOptions{Services: []string{"web"}})
	if err != nil {
		t.Fatal(err)
	}
	if up := h.compose.RunsWith("up"); !slices.Equal(up[0], []string{"up", "--detach", "--wait", "--remove-orphans", "web", "worker"}) {
		t.Fatalf("up %v", up)
	}
	if !res.Bootstrapped || !strings.Contains(h.stderr.String(), "mutti: also starting worker for the bootstrap") {
		t.Fatalf("bootstrapped=%v stderr %q", res.Bootstrapped, h.stderr.String())
	}
	if got := seedRuns(h); got != 1 {
		t.Fatalf("bootstrap ran %d times", got)
	}

	if _, err := h.app.Up(ctx, root, UpOptions{Services: []string{"web"}}); err != nil {
		t.Fatal(err)
	}
	if up := h.compose.RunsWith("up"); !slices.Equal(up[1], []string{"up", "--detach", "--wait", "--remove-orphans", "web"}) {
		t.Fatalf("up after the bootstrap %v", up)
	}
	if got := seedRuns(h); got != 1 {
		t.Fatalf("bootstrap ran %d times", got)
	}
}

func TestUpFailsWhenABootstrapServiceDoesNotRun(t *testing.T) {
	root := newRepo(t, "shop")
	m := &compose.Model{Services: map[string]compose.Service{"web": {}, "tool": {Profiles: []string{"tools"}}}}
	m.XMutti = []byte(`{"hooks":{"bootstrap":[{"service":"web","run":"seed"},{"service":"tool","run":"index"}]}}`)
	h := newHarness(t, m)

	for _, services := range [][]string{nil, {"web"}} {
		_, err := h.app.Up(ctx, root, UpOptions{Services: services})
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeHookFailed || e.Message != "bootstrap hook 2 needs tool, which is not running" ||
			e.Hint != "tool is in profile tools: start with --profile tools" {
			t.Fatalf("up %v: got %v", services, err)
		}
	}
	if up := h.compose.RunsWith("up"); slices.Contains(up[len(up)-1], "tool") {
		t.Fatalf("started a service of an inactive profile: %v", up)
	}
	if _, ok, _ := h.eng.InspectVolume(ctx, bootstrapVolume("shop")); ok {
		t.Fatal("bootstrap marked done")
	}
	if got := seedRuns(h); got != 0 {
		t.Fatalf("ran %d hooks before finding the missing service", got)
	}

	res, err := h.app.Up(ctx, root, UpOptions{Selection: Selection{Profiles: []string{"tools"}}})
	if err != nil || !res.Bootstrapped {
		t.Fatalf("with profile: %+v %v", res, err)
	}
}

func TestHooksFailWhenContainersCannotBeListed(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel())
	inst, err := h.app.Resolve(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	h.eng.FailOn = map[string]error{"ListContainers": engine.ErrUnavailable}
	if err := h.app.runHooks(ctx, inst, compose.Spec{}, "post-up", inst.Config.Hooks.PostUp); appErrCode(err) != CodeDockerUnavailable {
		t.Fatal(err)
	}
	if err := h.app.runBootstrap(ctx, inst, compose.Spec{}); appErrCode(err) != CodeDockerUnavailable {
		t.Fatal(err)
	}
}

func TestRestartReturnsOnceTheServicesAreHealthyAgain(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel())
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Stop(ctx, root, Selection{}, "worker"); err != nil {
		t.Fatal(err)
	}
	h.compose.Runs = nil
	if _, err := h.app.Restart(ctx, root, Selection{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Restart(ctx, root, Selection{}, "web"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"stop", "web"},
		{"up", "--wait", "--no-recreate", "--no-deps", "--no-build", "web"},
		{"stop", "web"},
		{"up", "--wait", "--no-recreate", "--no-deps", "--no-build", "web"},
	}
	if diff := cmp.Diff(want, h.compose.Runs); diff != "" {
		t.Fatalf("runs (-want +got):\n%s", diff)
	}
	inst, err := h.app.Resolve(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if running, _ := h.app.runningServices(ctx, inst); !running["web"] || running["worker"] {
		t.Fatalf("running after the restart: %v", running)
	}

	if _, err := h.app.Stop(ctx, root, Selection{}); err != nil {
		t.Fatal(err)
	}
	h.compose.Runs = nil
	if _, err := h.app.Restart(ctx, root, Selection{}); err != nil || len(h.compose.Runs) != 0 {
		t.Fatalf("nothing running, nothing to restart: %v %v", h.compose.Runs, err)
	}

	h.compose.Exit = func(args []string) int { return map[string]int{"up": 1}[args[0]] }
	if _, err := h.app.Restart(ctx, root, Selection{}, "web"); appErrCode(err) != CodeComposeFailed {
		t.Fatalf("waiting fails: %v", err)
	}
	h.eng.OnCall = func(method string) error {
		if method == "ListContainers" {
			return engine.ErrUnavailable
		}
		return nil
	}
	if _, err := h.app.Restart(ctx, root, Selection{}); appErrCode(err) != CodeDockerUnavailable {
		t.Fatalf("docker gone: %v", err)
	}
}

func TestBootstrapFailsWhenItsServiceStopped(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel()) // bootstrap in worker
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Stop(ctx, root, Selection{}, "worker"); err != nil {
		t.Fatal(err)
	}
	inst, err := h.app.Resolve(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var e *Error
	if err := h.app.runBootstrap(ctx, inst, compose.Spec{}); !errors.As(err, &e) || e.Hint != "see why with: mutti logs worker" {
		t.Fatalf("got %v", err)
	}
}

func TestOverlaySetsGetOwnOverrides(t *testing.T) {
	root := newRepo(t, "shop")
	m := webModel()
	m.XMutti = []byte(`{"overlays":{"a":["a.yml"],"b":["b.yml"],"a-b":["ab.yml"]}}`)
	h := newHarness(t, m)
	for _, sel := range [][]string{{"a", "b"}, {"a-b"}} {
		if _, err := h.app.Up(ctx, root, UpOptions{Selection: Selection{Overlays: sel}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"compose+a+b.yml", "compose+a-b.yml"} {
		if _, err := os.Stat(filepath.Join(root, ".mutti", "local", name)); err != nil {
			t.Error(err)
		}
	}
}

func TestUpStartsProfiledServicesOnlyWithTheirProfile(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, &compose.Model{Services: map[string]compose.Service{"web": {}, "tool": {Profiles: []string{"tools"}}}})
	started := func() int {
		cs, _ := h.eng.ListContainers(ctx, engine.LabelComposeService+"=tool")
		return len(cs)
	}
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil || started() != 0 {
		t.Fatalf("without profile: %d %v", started(), err)
	}
	if _, err := h.app.Up(ctx, root, UpOptions{Selection: Selection{Profiles: []string{"tools"}}}); err != nil || started() != 1 {
		t.Fatalf("with profile: %d %v", started(), err)
	}
}

func TestStopAndDownReachServicesStartedByName(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, &compose.Model{Services: map[string]compose.Service{"web": {}, "tool": {Profiles: []string{"tools"}}}})
	tool := func() []engine.Container {
		cs, _ := h.eng.ListContainers(ctx, engine.LabelComposeService+"=tool")
		return cs
	}
	if _, err := h.app.Up(ctx, root, UpOptions{Services: []string{"tool"}}); err != nil || len(tool()) != 1 {
		t.Fatalf("up tool: %v", err)
	}
	if _, err := h.app.Stop(ctx, root, Selection{}); err != nil || tool()[0].State != "exited" {
		t.Fatalf("stop left the tool %+v: %v", tool(), err)
	}
	if _, err := h.app.Down(ctx, root, Selection{}); err != nil || len(tool()) != 0 {
		t.Fatalf("down left the tool %+v: %v", tool(), err)
	}
}

func TestPostUpHookRunsWhenItsFilesChanged(t *testing.T) {
	root := newRepo(t, "shop")
	writeFile(t, filepath.Join(root, "composer.lock"), "v1")
	model := func(run string) *compose.Model {
		m := webModel()
		m.XMutti = []byte(`{"hooks":{"post-up":[{"service":"web","run":"` + run + `","when-changed":["composer.lock","*.json"]}]}}`)
		return m
	}
	h := newHarness(t, model("install"))
	installs := func() int {
		t.Helper()
		h.compose.Runs = nil
		if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
			t.Fatal(err)
		}
		return len(h.compose.RunsWith("exec"))
	}
	if n := installs(); n != 1 {
		t.Fatalf("first up: %d runs", n)
	}
	if n := installs(); n != 0 {
		t.Fatalf("nothing changed: %d runs", n)
	}
	writeFile(t, filepath.Join(root, "composer.lock"), "v2")
	if n := installs(); n != 1 {
		t.Fatalf("file changed: %d runs", n)
	}
	writeFile(t, filepath.Join(root, "package.json"), "{}")
	if n := installs(); n != 1 {
		t.Fatalf("file added: %d runs", n)
	}
	h.compose.ConfigFn = func(compose.Spec) (*compose.Model, error) { return model("install --dev"), nil }
	if n := installs(); n != 1 {
		t.Fatalf("hook changed: %d runs", n)
	}
	if vols, _ := h.eng.ListVolumes(ctx, engine.LabelRole+"="+RoleHook); len(vols) != 1 {
		t.Fatalf("markers %+v", vols)
	}

	h.compose.Runs = nil
	if _, err := h.app.Reset(ctx, root, UpOptions{}); err != nil || len(h.compose.RunsWith("exec")) != 1 {
		t.Fatalf("after reset: %v %v", err, h.compose.Runs)
	}

	h.compose.Exit = func(args []string) int {
		if slices.Contains(args, "exec") {
			return 1
		}
		return 0
	}
	writeFile(t, filepath.Join(root, "composer.lock"), "v3")
	if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeHookFailed {
		t.Fatal(err)
	}
	h.compose.Exit = nil
	if n := installs(); n != 1 {
		t.Fatalf("after a failure: %d runs", n)
	}

	if _, err := h.app.Destroy(ctx, root); err != nil {
		t.Fatal(err)
	}
	if vols, _ := h.eng.ListVolumes(ctx, engine.LabelRole+"="+RoleHook); len(vols) != 0 {
		t.Fatalf("markers after destroy %+v", vols)
	}
}

// volumesFail fails one volume method, only for names or filters containing about.
type volumesFail struct {
	engine.Engine
	method, about string
}

func (e volumesFail) fails(method, about string) bool {
	return e.method == method && strings.Contains(about, e.about)
}

func (e volumesFail) InspectVolume(ctx context.Context, name string) (engine.Volume, bool, error) {
	if e.fails("InspectVolume", name) {
		return engine.Volume{}, false, engine.ErrUnavailable
	}
	return e.Engine.InspectVolume(ctx, name)
}

func (e volumesFail) CreateVolume(ctx context.Context, name string, labels map[string]string) (engine.Volume, error) {
	if e.fails("CreateVolume", name) {
		return engine.Volume{}, engine.ErrUnavailable
	}
	return e.Engine.CreateVolume(ctx, name, labels)
}

func (e volumesFail) RemoveVolume(ctx context.Context, name string) error {
	if e.fails("RemoveVolume", name) {
		return engine.ErrUnavailable
	}
	return e.Engine.RemoveVolume(ctx, name)
}

func (e volumesFail) ListVolumes(ctx context.Context, filters ...string) ([]engine.Volume, error) {
	if e.fails("ListVolumes", strings.Join(filters, ",")) {
		return nil, engine.ErrUnavailable
	}
	return e.Engine.ListVolumes(ctx, filters...)
}

func TestHookMarkerFailures(t *testing.T) {
	root := newRepo(t, "shop")
	writeFile(t, filepath.Join(root, "composer.lock"), "v1")
	m := webModel()
	m.XMutti = []byte(`{"hooks":{"post-up":[{"service":"web","run":"install","when-changed":["composer.lock"]}]}}`)
	setup := func(t *testing.T) *harness {
		h := newHarness(t, m)
		if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(root, "composer.lock"), t.Name())
		return h
	}
	for _, method := range []string{"InspectVolume", "ListVolumes", "RemoveVolume", "CreateVolume"} {
		t.Run(method, func(t *testing.T) {
			h := setup(t)
			h.app.Engine = volumesFail{Engine: h.eng, method: method, about: "hook"}
			if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeDockerUnavailable {
				t.Fatal(err)
			}
		})
	}
	t.Run("reset", func(t *testing.T) {
		h := setup(t)
		h.app.Engine = volumesFail{Engine: h.eng, method: "ListVolumes", about: "hook"}
		if _, err := h.app.Reset(ctx, root, UpOptions{}); appErrCode(err) != CodeDockerUnavailable {
			t.Fatal(err)
		}
	})
	t.Run("destroy", func(t *testing.T) {
		h := setup(t)
		h.app.Engine = volumesFail{Engine: h.eng, method: "RemoveVolume", about: "hook"}
		if _, err := h.app.Destroy(ctx, root); appErrCode(err) != CodeDockerUnavailable {
			t.Fatal(err)
		}
	})
	t.Run("worktree gone", func(t *testing.T) {
		inst := &Instance{Name: "shop", Root: filepath.Join(t.TempDir(), "gone")}
		if _, err := newHarness(t, webModel()).app.hookMarker(ctx, inst, "post-up", 0, project.Hook{WhenChanged: []string{"x"}}); err == nil || !strings.Contains(err.Error(), "post-up hook 1") {
			t.Fatal(err)
		}
	})
}

// seedRuns counts the runs of the bootstrap hook "seed".
func TestHooksPrintAStatusLineAndTheirOutputOnlyWhenTheyFail(t *testing.T) {
	root := newRepo(t, "shop")
	h := newHarness(t, hookModel())
	var out strings.Builder
	h.app.IO.Out, h.app.IO.Err = &out, &out
	h.compose.Stdout = func(args []string) string {
		return map[string]string{"seed": "seeding\n", "warm": "warming"}[args[len(args)-1]]
	}
	h.compose.Exit = func(args []string) int { return map[string]int{"warm": 2}[args[len(args)-1]] }

	if _, err := h.app.Up(ctx, root, UpOptions{}); appErrCode(err) != CodeHookFailed {
		t.Fatalf("up: %v", err)
	}
	got := out.String()
	for _, want := range []string{"mutti: bootstrap 1/1 worker ... ok 0s\n", "mutti: post-up 1/1 web ... failed\nwarming\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "seeding") {
		t.Errorf("output of a hook that succeeded:\n%s", got)
	}

	out.Reset()
	h.app.Verbose = true
	h.compose.Exit = nil
	if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "warming") || strings.Contains(got, "post-up 1/1") {
		t.Errorf("verbose streams the output instead:\n%s", got)
	}
}

func seedRuns(h *harness) int {
	n := 0
	for _, args := range h.compose.RunsWith("exec") {
		if args[len(args)-1] == "seed" {
			n++
		}
	}
	return n
}

func TestWhenChangedWatchesDirectoriesAndNestedFiles(t *testing.T) {
	root := newRepo(t, "shop")
	writeFile(t, filepath.Join(root, "migrations", "v1.sql"), "1")
	writeFile(t, filepath.Join(root, "migrations", "2026", "v2.sql"), "2")
	writeFile(t, filepath.Join(root, "packages", "a", "deep", "composer.lock"), "a")
	if err := os.Symlink(filepath.Join(root, "migrations", "2026"), filepath.Join(root, "migrations", "current")); err != nil {
		t.Fatal(err)
	}
	m := webModel()
	m.XMutti = []byte(`{"hooks":{"post-up":[{"service":"web","run":"migrate","when-changed":["migrations","packages/**/composer.lock"]}]}}`)
	h := newHarness(t, m)
	runs := func() int {
		t.Helper()
		h.compose.Runs = nil
		if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
			t.Fatal(err)
		}
		return len(h.compose.RunsWith("exec"))
	}
	if n := runs(); n != 1 {
		t.Fatalf("first up: %d runs", n)
	}
	if n := runs(); n != 0 {
		t.Fatalf("nothing changed: %d runs", n)
	}
	for _, changed := range []string{"migrations/2026/v2.sql", "migrations/2027/v3.sql", "packages/a/deep/composer.lock"} {
		writeFile(t, filepath.Join(root, changed), "changed")
		if n := runs(); n != 1 {
			t.Fatalf("%s changed: %d runs", changed, n)
		}
	}
	if err := os.Remove(filepath.Join(root, "migrations", "current")); err != nil {
		t.Fatal(err)
	}
	if n := runs(); n != 1 {
		t.Fatalf("symlink removed: %d runs", n)
	}
}

type ignoredDirsFail struct{ gitdir.Git }

func (ignoredDirsFail) IgnoredDirs(context.Context, string) ([]string, error) {
	return nil, errors.New("git exploded")
}

func TestWhenChangedSkipsDirectoriesGitIgnores(t *testing.T) {
	root := newRepo(t, "shop")
	writeFile(t, filepath.Join(root, ".gitignore"), "node_modules/\nvendor/\n")
	for _, f := range []string{"packages/a/package.json", "node_modules/x/package.json", "packages/a/node_modules/y/package.json", "vendor/autoload.php"} {
		writeFile(t, filepath.Join(root, f), "1")
	}
	m := webModel()
	m.XMutti = []byte(`{"hooks":{"post-up":[{"service":"web","run":"install","when-changed":["**/package.json","vendor"]}]}}`)
	h := newHarness(t, m)
	runs := func() int {
		t.Helper()
		h.compose.Runs = nil
		if _, err := h.app.Up(ctx, root, UpOptions{}); err != nil {
			t.Fatal(err)
		}
		return len(h.compose.RunsWith("exec"))
	}
	if n := runs(); n != 1 {
		t.Fatalf("first up: %d runs", n)
	}
	for _, ignored := range []string{"node_modules/x/package.json", "packages/a/node_modules/y/package.json"} {
		writeFile(t, filepath.Join(root, ignored), "installed")
		if n := runs(); n != 0 {
			t.Fatalf("%s changed: %d runs", ignored, n)
		}
	}
	for _, watched := range []string{"packages/a/package.json", "vendor/autoload.php"} {
		writeFile(t, filepath.Join(root, watched), "changed")
		if n := runs(); n != 1 {
			t.Fatalf("%s changed: %d runs", watched, n)
		}
	}

	h.app.Git = ignoredDirsFail{}
	if _, err := h.app.Up(ctx, root, UpOptions{}); err == nil || !strings.Contains(err.Error(), "post-up hook 1: git exploded") {
		t.Fatal(err)
	}
}
