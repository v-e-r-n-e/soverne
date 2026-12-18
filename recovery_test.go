package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func TestAllTargetCombinations(t *testing.T) {
	c, err := loadCatalog()
	must(t, err)
	all, err := c.selectGroups("ultra", nil)
	must(t, err)
	file := filepath.Join(t.TempDir(), "plan.json")
	for mask := 1; mask < 16; mask++ {
		var systems []string
		for i, name := range targetNames {
			if mask&(1<<i) != 0 {
				systems = append(systems, name)
			}
		}
		filtered, e := all.forSystems(systems)
		must(t, e)
		b, e := json.Marshal(filtered.plan(c))
		must(t, e)
		must(t, os.WriteFile(file, b, 0600))
		saved, e := c.readPlan(file)
		must(t, e)
		if len(saved.Files) != len(filtered.Files) || saved.Bytes != filtered.Bytes {
			t.Fatal("plan changed")
		}
		paths := map[string]bool{}
		var amount int64
		for _, f := range saved.Files {
			if paths[f.Path] || len(f.Tags) < 4 {
				t.Fatal("duplicate or untagged", f.Path)
			}
			for _, lock := range f.Locks {
				if !slices.Contains(systems, strings.Split(lock, "-")[1]) {
					t.Fatal("emitted partial lock for excluded OS", lock)
				}
			}
			paths[f.Path] = true
			amount += f.Size
		}
		if amount != saved.Bytes {
			t.Fatal("incorrect bytes")
		}
		for _, f := range all.Files {
			expected := slices.Contains(f.Tags, "os:all")
			for _, name := range systems {
				if slices.Contains(f.Tags, "os:"+name) {
					expected = true
				}
			}
			if paths[f.Path] != expected {
				t.Fatal(mask, f.Path)
			}
		}
	}
	for _, bad := range [][]string{{}, {"windows", "windows"}, {"unknown"}, {"../..."}} {
		if _, e := all.forSystems(bad); e == nil {
			t.Error("accepted invalid target", bad)
		}
	}
}

func testSelection(text string) (*Catalog, Selection, File) {
	f := File{Path: "one/file", SHA: hexsum([]byte(text)), Size: int64(len(text)), URL: "https://example.invalid/test", Tags: []string{"os:all"}}
	g := Group{ID: "one", Title: "Example", Files: []File{f}, Bytes: f.Size, Tier: 1, Sources: []Source{{Name: "Test"}}}
	return &Catalog{Edition: "example", Hash: f.SHA, Groups: []Group{g}}, Selection{Groups: []Group{g}, Files: g.Files, Bytes: f.Size}, f
}

func TestOfflineBackupRestore(t *testing.T) {
	c, s, f := testSelection("this is a verified example")
	src, backup, restored := t.TempDir(), t.TempDir(), t.TempDir()
	seed := func(dir string, suffix, value string) {
		r, e := archiveRoot(dir, true)
		must(t, e)
		defer r.Close()
		must(t, safeDirs(r, f.Path, true))
		must(t, r.WriteFile(f.Path+suffix, []byte(value), 0600))
	}
	seed(src, "", "this is a verified example")
	seed(backup, ".part", "this is ")
	seed(backup, ".mine", "personal")
	seed(restored, ".part", "this is a")
	copyTo := func(from, to, cmd string) error { return localCommand(t.Context(), c, s, from, to, cmd, nil, true) }
	must(t, copyTo(src, backup, "backup"))
	must(t, copyTo(src, backup, "backup"))
	must(t, copyTo(backup, restored, "restore"))
	for _, d := range []string{src, backup, restored} {
		must(t, verifyLocal(t.Context(), d, s))
		if d != src {
			entries, e := filepath.Glob(filepath.Join(d, "Library", "plan-*.json"))
			must(t, e)
			if len(entries) != 1 {
				t.Fatal("expected one saved plan")
			}
			loaded, e := c.readPlan(entries[0])
			must(t, e)
			if loaded.Bytes != s.Bytes {
				t.Fatal("wrong plan on backup")
			}
		}
	}
	path := filepath.Join(backup, "Library", "one", "file")
	b, e := os.ReadFile(path + ".mine")
	must(t, e)
	if string(b) != "personal" {
		t.Fatal("overwrote unrelated file")
	}
	// Same size, wrong hash. A copy never trusts a log hit.
	bad := bytes.Repeat([]byte{'x'}, int(f.Size))
	must(t, os.WriteFile(path, bad, 0600))
	if err := copyTo(src, backup, "backup"); err == nil {
		t.Fatal("trusted corrupt destination")
	}
	b, e = os.ReadFile(path)
	must(t, e)
	if !bytes.Equal(b, bad) {
		t.Fatal("overwrote conflicting file")
	}
	missing := t.TempDir()
	if err := copyTo(backup, missing, "restore"); err == nil {
		t.Fatal("accepted corrupt backup")
	}
	if _, err := os.Stat(filepath.Join(missing, "Library", "one", "file")); !os.IsNotExist(err) {
		t.Fatal("published corrupted copy")
	}
	if err := copyTo(src, src, "backup"); err == nil {
		t.Fatal("same folder")
	}
	if err := copyTo(src, filepath.Join(src, "Library"), "backup"); err == nil {
		t.Fatal("nested copy")
	}
	empty := t.TempDir()
	must(t, localCommand(t.Context(), c, s, src, empty, "backup", bufio.NewReader(strings.NewReader("NO\n")), false))
	if _, err := os.Stat(filepath.Join(empty, "Library")); !os.IsNotExist(err) {
		t.Fatal("wrote before confirmation")
	}
}

func TestCheckpointRecovery(t *testing.T) {
	for _, mode := range []string{"dirty-tail", "torn-record", "bad-prefix", "truncated-data", "cancelled", "valid"} {
		t.Run(mode, func(t *testing.T) {
			r, e := archiveRoot(t.TempDir(), true)
			must(t, e)
			defer r.Close()
			f := File{Size: checkpointBytes * 8, SHA: strings.Repeat("f", 64), Path: "test"}
			const path = "test.part"
			out, e := r.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
			must(t, e)
			w, e := resumeWriter(t.Context(), r, path, out, f, 0)
			must(t, e)
			for _, prefix := range []string{"first", "second"} {
				_, e = w.Write([]byte(prefix))
				must(t, e)
				must(t, w.commit())
			}
			must(t, w.ledger.Close())
			must(t, out.Close())
			want := "firstsecond"
			switch mode {
			case "dirty-tail":
				a, e := r.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
				must(t, e)
				_, e = a.WriteString("unflushed-data")
				must(t, e)
				must(t, a.Close())
			case "torn-record":
				a, e := r.OpenFile(path+".sov", os.O_APPEND|os.O_WRONLY, 0600)
				must(t, e)
				_, e = a.WriteString("torn write")
				must(t, e)
				must(t, a.Close())
			case "bad-prefix":
				must(t, r.WriteFile(path, []byte("firstcorrupt"), 0600))
				want = "first"
			case "truncated-data":
				must(t, r.WriteFile(path, []byte("firstse"), 0600))
				want = "first"
			}
			out, e = r.OpenFile(path, os.O_RDWR, 0600)
			must(t, e)
			defer out.Close()
			st, e := out.Stat()
			must(t, e)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "cancelled" {
				cancel()
			}
			w, e = resumeWriter(ctx, r, path, out, f, st.Size())
			if mode == "cancelled" {
				if !errors.Is(e, context.Canceled) {
					t.Fatal(e)
				}
				return
			}
			must(t, e)
			if w.pos != int64(len(want)) || fmt.Sprintf("%x", w.h.Sum(nil)) != hexsum([]byte(want)) {
				t.Fatalf("bad resume at %d", w.pos)
			}
			_, e = w.Write([]byte("!"))
			must(t, e)
			must(t, w.commit())
			// Reopen once more to check that the next checkpoint replaced any
			// damaged tail without leaving a hole or overwriting valid bytes.
			must(t, w.ledger.Close())
			st, e = out.Stat()
			must(t, e)
			w, e = resumeWriter(ctx, r, path, out, f, st.Size())
			must(t, e)
			if w.pos != int64(len(want)+1) || fmt.Sprintf("%x", w.h.Sum(nil)) != hexsum([]byte(want+"!")) {
				t.Fatalf("next checkpoint was lost at %d", w.pos)
			}
			must(t, w.finish(r, path))
			b, e := r.ReadFile(path)
			must(t, e)
			if string(b) != want+"!" {
				t.Fatal("bad tail", string(b))
			}
		})
	}
}

func TestTransferBounds(t *testing.T) {
	for _, tc := range []struct {
		status        int
		body, cr, enc string
		ok            bool
	}{
		{206, "def", "bytes 3-5/6", "", true},
		{200, "abcdef", "", "", true},
		{206, "def", "bytes 2-4/6", "", false},
		{200, "xxxdef", "", "", false},
		{200, "abcdefg", "", "", false},
		{200, "abcde", "", "", false},
		{200, "abcdef", "", "gzip", false},
		{416, "", "", "", false},
		{503, "", "", "", false},
	} {
		h := sha256.New()
		io.WriteString(h, "abc")
		var out bytes.Buffer
		err := consume(t.Context(), tc.status, -1, tc.cr, tc.enc, 0, strings.NewReader(tc.body), File{Size: 6}, &out, h, 3, new(progress), nil)
		if (err == nil) != tc.ok || out.Len() > 3 {
			t.Fatalf("unexpected result %+v %v", tc, err)
		}
	}
}
func TestGuideIsDataOnly(t *testing.T) {
	c, s, _ := testSelection("abc")
	s.Groups[0].Title = "</script><script>alert(1)</script>"
	r, e := archiveRoot(t.TempDir(), true)
	must(t, e)
	defer r.Close()
	name, e := writeGuide(c, r, s)
	must(t, e)
	b, e := r.ReadFile(name)
	must(t, e)
	if bytes.Contains(b, []byte("</script><script>alert")) || bytes.Contains(b, []byte("{{.")) {
		t.Fatal("unsafe guide")
	}
}

func TestVerificationLogRecoversAfterTornWrite(t *testing.T) {
	root, e := archiveRoot(t.TempDir(), true)
	must(t, e)
	defer root.Close()
	f := File{Path: "a", SHA: hexsum([]byte("hi")), Size: 2}
	must(t, root.WriteFile(f.Path, []byte("hi"), 0600))
	st, e := inspect(root, f.Path)
	must(t, e)
	j, e := openJournal(root)
	must(t, e)
	must(t, j.mark(root, f, false))
	must(t, j.out.Close())
	name := ".sovereign-verified.jsonl"
	line, e := root.ReadFile(name)
	must(t, e)
	must(t, root.WriteFile(name, append(line[:len(line)-1], []byte("torn")...), 0600))
	j, e = openJournal(root)
	must(t, e)
	if j.matches(f, st) {
		t.Fatal("accepted torn record")
	}
	must(t, j.mark(root, f, false))
	must(t, j.out.Close())
	j, e = openJournal(root)
	must(t, e)
	if !j.matches(f, st) {
		t.Fatal("torn tail swallowed the next record")
	}
	must(t, j.out.Close())
	bad := bytes.Replace(line, []byte(f.SHA), []byte(strings.Repeat("1", 64)), 1)
	must(t, root.WriteFile(name, bad, 0600))
	j, e = openJournal(root)
	must(t, e)
	defer j.out.Close()
	if len(j.records) != 0 {
		t.Fatal("trusted corrupt journal entry")
	}
}

// Run a writer in a child and terminate it between two real 64 MiB boundaries.
// The parent must recover exactly one checkpoint, even though more data is present.
func TestAbruptCheckpoint(t *testing.T) {
	if testing.Short() {
		t.Skip("large checkpoint fixture")
	}
	const name = "fixture.part"
	f := File{SHA: strings.Repeat("b", 64), Size: 2 * checkpointBytes, Path: "fixture"}
	if os.Getenv("SOVEREIGN_TEST_CHILD") == "partial" {
		root, e := os.OpenRoot(".")
		must(t, e)
		data, e := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		must(t, e)
		w, e := resumeWriter(t.Context(), root, name, data, f, 0)
		must(t, e)
		block := bytes.Repeat([]byte{42}, 1024*1024)
		for i := 0; i < 65; i++ {
			_, e = w.Write(block)
			must(t, e)
		}
		os.Exit(71)
	}
	tmp := t.TempDir()
	self, e := os.Executable()
	must(t, e)
	cmd := exec.CommandContext(t.Context(), self, "-test.run=^TestAbruptCheckpoint$")
	cmd.Dir = tmp
	cmd.Env = append(os.Environ(), "SOVEREIGN_TEST_CHILD=partial")
	out, e := cmd.CombinedOutput()
	var status *exec.ExitError
	if !errors.As(e, &status) || status.ExitCode() != 71 {
		t.Fatalf("child %v %s", e, out)
	}
	root, e := os.OpenRoot(tmp)
	must(t, e)
	defer root.Close()
	st, e := root.Stat(name)
	must(t, e)
	if st.Size() != 65<<20 {
		t.Fatal("fixture incomplete")
	}
	data, e := root.OpenFile(name, os.O_RDWR, 0600)
	must(t, e)
	defer data.Close()
	w, e := resumeWriter(t.Context(), root, name, data, f, st.Size())
	must(t, e)
	defer w.ledger.Close()
	st, e = root.Stat(name)
	must(t, e)
	if w.pos != checkpointBytes || st.Size() != checkpointBytes {
		t.Fatal("did not resume at the durable boundary")
	}
}

func TestChangedDrive(t *testing.T) {
	dir := t.TempDir()
	mount := filepath.Join(dir, "mounted")
	must(t, os.Mkdir(mount, 0700))
	check, e := watchFolders(dir, mount)
	must(t, e)
	must(t, check())
	must(t, os.Rename(mount, filepath.Join(dir, "other")))
	must(t, os.Mkdir(mount, 0700))
	if check() == nil {
		t.Fatal("replacement mount was accepted")
	}
}

func TestRejectAmbiguousTargets(t *testing.T) {
	c, s, _ := testSelection("a")
	file := filepath.Join(t.TempDir(), "plan.json")
	b, e := json.Marshal(s.plan(c))
	must(t, e)
	for _, extra := range []string{"\"systems\":null", "\"systems\":[]", "\"Systems\":[\"linux\"]", "\"systems\":[\"linux\"],\"systems\":[\"windows\"]", "\"groups\":[\"one\"]"} {
		must(t, os.WriteFile(file, []byte("{"+extra+","+string(b[1:])), 0600))
		if _, err := c.readPlan(file); err == nil {
			t.Fatal("accepted", extra)
		}
	}
}

func TestSelectedEnvironments(t *testing.T) {
	c, e := loadCatalog()
	must(t, e)
	s, e := c.selectGroups("", []string{"serve-python", "qwen-native"})
	must(t, e)
	s, e = s.forSystems([]string{"macos"})
	must(t, e)
	if !strings.Contains(s.servingNotes(), "workbench") {
		t.Fatal("missing companion warning")
	}
	r, e := archiveRoot(t.TempDir(), true)
	must(t, e)
	defer r.Close()
	_, e = writeGuide(c, r, s)
	must(t, e)
	dir := "environments-" + version
	names, e := fs.ReadDir(r.FS(), dir)
	must(t, e)
	if len(names) != 3 {
		t.Fatal("expected exactly three macOS locks", len(names))
	}
	wheels := map[string]string{}
	for _, f := range s.Files {
		wheels["./"+f.Path] = f.SHA
	}
	for _, n := range names {
		if !strings.HasSuffix(n.Name(), "-macos-arm64.txt") {
			t.Fatal("wrong OS", n.Name())
		}
		data, e := r.ReadFile(dir + "/" + n.Name())
		must(t, e)
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			fields := strings.Fields(line)
			if len(fields) != 4 || wheels[fields[0]] == "" || fields[1] != "--hash=sha256:"+wheels[fields[0]] || fields[2] != "#" || !strings.Contains(fields[3], "==") {
				t.Fatal("invalid pinned local wheel", line)
			}
		}
	}
}

func TestAllocationBudget(t *testing.T) {
	const unit = 128 << 10
	for size, want := range map[int64]int64{0: 0, 1: unit, unit: unit, unit + 1: unit * 2, (1 << 34) - 1: 1 << 34} {
		if allocated(size, unit) != want {
			t.Fatal("bad allocation", size)
		}
	}
	root := t.TempDir()
	_, u, e := spaceInfo(root)
	must(t, e)
	s := Selection{Files: []File{{Path: "example", Size: u + 1}, {Path: "other", Size: 5}}}
	need, _, e := preflight(root, s)
	must(t, e)
	if need != allocated(u+1, u)+allocated(5, u) {
		t.Fatal("incorrect empty volume budget")
	}
	r, e := archiveRoot(root, true)
	must(t, e)
	must(t, r.WriteFile("example.part", []byte("x"), 0600))
	must(t, r.WriteFile("other", []byte("12345"), 0600))
	must(t, r.Close())
	need, _, e = preflight(root, s)
	must(t, e)
	if need != u {
		t.Fatal("incorrect resume budget", need)
	}
}
