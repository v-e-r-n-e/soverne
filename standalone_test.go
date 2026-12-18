package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStandaloneAndPackagedLaunch(t *testing.T) {
	c := catalogFixture(t)
	dir := t.TempDir()
	exe := filepath.Join(dir, "renamed-program")
	if _, err := c.defaultSelection(exe, false, nil, io.Discard); err == nil {
		t.Fatal("non-interactive command needs an explicit selection")
	}
	for i, profile := range []string{"trial", "large", "extra-large", "ultra"} {
		want, err := c.selectGroups(profile, nil)
		check(t, err)
		r := bufio.NewReader(strings.NewReader(string(rune('1'+i)) + "\n"))
		got, err := c.defaultSelection(exe, true, r, io.Discard)
		check(t, err)
		if !reflect.DeepEqual(got.plan(c), want.plan(c)) || got.Bytes != want.Bytes {
			t.Fatal("preset mismatch", profile)
		}
	}
	for _, s := range []string{"", "\n", "4"} {
		if _, err := c.defaultSelection(exe, true, bufio.NewReader(strings.NewReader(s)), io.Discard); !errors.Is(err, errCancelled) {
			t.Fatalf("unexpected confirmation for %q", s)
		}
	}
	plan := filepath.Join(dir, "soverne-plan.json")
	custom, err := c.selectGroups("", []string{"paperback"})
	check(t, err)
	b, err := json.Marshal(custom.plan(c))
	check(t, err)
	check(t, os.WriteFile(plan, b, 0600))
	for _, interactive := range []bool{true, false} {
		r := bufio.NewReader(strings.NewReader("4\n"))
		got, err := c.defaultSelection(exe, interactive, r, io.Discard)
		check(t, err)
		if !reflect.DeepEqual(got.plan(c), custom.plan(c)) {
			t.Fatal("adjacent plan changed")
		}
		if s, _ := r.ReadString('\n'); s != "4\n" {
			t.Fatal("program asked twice for a selection")
		}
	}
	check(t, os.WriteFile(plan, []byte("{}"), 0600))
	if _, err := c.defaultSelection(exe, true, bufio.NewReader(strings.NewReader("4\n")), io.Discard); err == nil {
		t.Fatal("broken plan should not fall back to a preset")
	}
	if !strings.Contains(license, "MIT") || !strings.Contains(notices, "vendor/") {
		t.Fatal("expected embedded licenses")
	}
}

func TestChooseExistingFolderPrompt(t *testing.T) {
	home := t.TempDir()
	drive := filepath.Join(home, "Second Drive")
	for _, input := range []string{drive + "\n", "'" + drive + "'\n", "\"" + drive + "\"\r\n", "\n", "", "relative\n"} {
		got, err := chooseFolder(home, bufio.NewReader(strings.NewReader(input)), io.Discard)
		switch input {
		case "":
			if !errors.Is(err, errCancelled) {
				t.Fatalf("EOF %v", err)
			}
		case "relative\n":
			if err == nil {
				t.Fatal("accepted a relative path")
			}
		case "\n":
			if err != nil || got != home {
				t.Fatal("default folder", got)
			}
		default:
			if err != nil || got != drive {
				t.Fatal("folder changed", got, err)
			}
		}
	}
}
