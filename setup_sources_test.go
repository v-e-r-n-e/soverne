package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPolicyOfflineSetupDetails(t *testing.T) {
	c, sel, _ := testSelection("offline")
	c.Groups[0].Sources[0].Rights = "sample terms"
	c.Groups[0].Sources[0].Version = "v123"
	c.Groups[0].Serving = []Serving{{
		Source: 0, Engine: "Fixture", Systems: []string{"linux", "macos"},
		Needs: []string{"shared"}, BySystem: map[string][]string{"macos": {"processor"}, "linux": {"wheels", "accelerator"}},
		Setup: "run locally",
	}}
	var b bytes.Buffer
	must(t, c.browse(&b, []string{"fixture"}, true))
	for _, expected := range []string{"linux, macos", "Keep shared", "Keep for linux", "wheels, accelerator", "Keep for macos", "processor", "run locally"} {
		if !strings.Contains(b.String(), expected) {
			t.Errorf("setup omitted %q in %q", expected, b.String())
		}
	}
	b.Reset()
	must(t, c.browse(&b, []string{"macos", "processor"}, true))
	b.Reset()
	must(t, sel.showSources(&b, false))
	for _, expected := range []string{"sample terms", "v123"} {
		if !strings.Contains(b.String(), expected) {
			t.Errorf("sources omitted %q", expected)
		}
	}
}
