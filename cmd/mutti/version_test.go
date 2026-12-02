package main

import (
	"runtime/debug"
	"testing"
)

func TestRelease(t *testing.T) {
	tests := map[string]string{
		"v0.3.2":                               "v0.3.2",
		"v0.3.2-0.20261202151540-4ffe13d03220": "dev",
		"v0.0.0-20261202151540-4ffe13d03220":   "dev",
		"(devel)":                              "dev",
		"":                                     "dev",
	}
	for module, want := range tests {
		if got := release("dev", &debug.BuildInfo{Main: debug.Module{Version: module}}, true); got != want {
			t.Errorf("%q: got %q, want %q", module, got, want)
		}
	}
	if got := release("dev", nil, false); got != "dev" {
		t.Errorf("without build info: %q", got)
	}
	if got := release("0.3.2", &debug.BuildInfo{Main: debug.Module{Version: "v0.0.0-x"}}, true); got != "0.3.2" {
		t.Errorf("release build: %q", got)
	}
}
