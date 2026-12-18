package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func importSeed(t *testing.T, root, rel, data string) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	must(t, os.MkdirAll(filepath.Dir(full), 0755))
	must(t, os.WriteFile(full, []byte(data), 0600))
	return full
}

func requireImportData(t *testing.T, name, want string) {
	t.Helper()
	b, err := os.ReadFile(name)
	must(t, err)
	if string(b) != want {
		t.Fatalf("unexpected content at %s", name)
	}
}

func requireAbsent(t *testing.T, p string) {
	t.Helper()
	if _, e := os.Lstat(p); !os.IsNotExist(e) {
		t.Fatalf("unexpected file at %s: %v", p, e)
	}
}

func TestImportSelection(t *testing.T) {
	c, _, f := testSelection("cats")
	src, dst := t.TempDir(), t.TempDir()
	first := importSeed(t, src, "torrent/tree/file", "cats")
	// Same name and size can identify several different files. A bad
	// candidate must not prevent a later good match.
	importSeed(t, src, "aaa/file", "xxxx")
	importSeed(t, src, "torrent/another/file", "dogs")
	table := []struct{ name, data, cache string }{
		{"one/second/file", "dogs", "torrent/another/file"},
		{"one/routed.gguf", "owl", "hub/blobs/" + hexsum([]byte("owl"))},
		{"one/model", "ferret", "ollama/blobs/sha256-" + hexsum([]byte("ferret"))},
		{"one/config.json", "lynx", "hub/models--example/blobs/" + strings.Repeat("a", 40)},
		{"one/renamed", "catfish", "repo/original file"},
		{"one/empty", "", "nested/empty"},
	}
	for _, item := range table {
		if item.name != "one/second/file" {
			importSeed(t, src, item.cache, item.data)
		}
		g := &c.Groups[0]
		file := File{Path: item.name, Size: int64(len(item.data)), SHA: hexsum([]byte(item.data)), URL: "https://example.invalid/base"}
		if item.name == "one/renamed" {
			file.URL = "https://example.invalid/revision/original%20file"
		}
		g.Files = append(g.Files, file)
		g.Bytes += file.Size
	}
	// This unmatched file exceeds available storage, yet all others must import.
	missing := File{Path: "one/missing", Size: 1 << 58, SHA: hexsum([]byte("absent")), URL: "https://example.invalid/absent"}
	c.Groups[0].Files = append(c.Groups[0].Files, missing)
	c.Groups[0].Bytes += missing.Size
	selected, e := c.selectGroups("large", nil)
	must(t, e)
	must(t, importCommand(t.Context(), c, selected, src, dst, nil, true))
	requireImportData(t, first, "cats")
	lib := filepath.Join(dst, "Library")
	requireImportData(t, filepath.Join(lib, f.Path), "cats")
	for _, item := range table {
		requireImportData(t, filepath.Join(lib, item.name), item.data)
		requireImportData(t, filepath.Join(src, item.cache), item.data)
	}
	requireAbsent(t, filepath.Join(lib, missing.Path))
	requireAbsent(t, filepath.Join(lib, missing.Path+".part"))
	plans, e := filepath.Glob(filepath.Join(lib, "plan-*.json"))
	must(t, e)
	if len(plans) != 1 {
		t.Fatal("expected recovery plan")
	}
	saved, e := c.readPlan(plans[0])
	must(t, e)
	if saved.Bytes != selected.Bytes {
		t.Fatal("partial import changed plan")
	}
	html, e := os.ReadFile(filepath.Join(lib, "START.html"))
	must(t, e)
	if bytes.Contains(html, []byte(src)) || bytes.Contains(html, []byte("torrent/tree")) {
		t.Fatal("leaked local path")
	}
	r, e := archiveRoot(dst, false)
	must(t, e)
	defer r.Close()
	j, e := openJournal(r)
	must(t, e)
	defer j.out.Close()
	for _, item := range selected.Files[:len(selected.Files)-1] {
		st, e := inspect(r, item.Path)
		must(t, e)
		if !j.matches(item, st) {
			t.Fatalf("missing verification record for %s", item.Path)
		}
	}
}

func TestImportResumeAndNoOverwrite(t *testing.T) {
	c, s, f := testSelection("abcdefgh")
	dir := t.TempDir()
	src := filepath.Join(dir, "torrent")
	source := importSeed(t, src, "file", "abcdefgh")
	part := importSeed(t, dir, "Library/one/file.part", "abcX")
	prefix := "abc"
	line := fmt.Sprintf("%s %d %s", f.SHA, len(prefix), hexsum([]byte(prefix)))
	ledger := importSeed(t, dir, "Library/one/file.part.sov", line+" "+hexsum([]byte(line))+"\n")
	// Simulate a valid checkpoint with an uncommitted tail.
	must(t, importCommand(t.Context(), c, s, src, dir, nil, true))
	requireAbsent(t, part)
	requireAbsent(t, ledger)
	dest := strings.TrimSuffix(part, ".part")
	requireImportData(t, dest, "abcdefgh")
	must(t, verifyLocal(t.Context(), dir, s))
	// An import checks actual bytes, even if an older journal record matches.
	st, e := os.Stat(dest)
	must(t, e)
	must(t, os.WriteFile(dest, []byte("xxxxxxxx"), 0600))
	must(t, os.Chtimes(dest, st.ModTime(), st.ModTime()))
	if e := importCommand(t.Context(), c, s, src, dir, nil, true); e == nil {
		t.Fatal("accepted corrupt destination")
	}
	requireImportData(t, dest, "xxxxxxxx")
	requireImportData(t, source, "abcdefgh")
}

func TestImportRejectUnsafeAndMismatched(t *testing.T) {
	c, s, _ := testSelection("abcdef")
	for _, mode := range []string{"bad-name", "bad-size", "bad-hash", "bad-cache", "bad-prefix", "old-part", "symlink", "directory-link", "symlink-root", "symlink-output", "source-inside", "dest-inside", "equal", "overlap", "cancelled", "refused", "locked"} {
		t.Run(mode, func(t *testing.T) {
			dst, src := t.TempDir(), t.TempDir()
			lib := filepath.Join(dst, "Library")
			ctx := t.Context()
			wrong := false
			link := func(from, to string) {
				if e := os.Symlink(from, to); e != nil {
					t.Skip(e)
				}
			}
			switch mode {
			case "bad-name":
				importSeed(t, src, "wrong", "abcdef")
			case "bad-size":
				importSeed(t, src, "file", "abc")
			case "bad-hash":
				importSeed(t, src, "file", "abxxxx")
			case "bad-cache":
				importSeed(t, src, "sha256-"+s.Files[0].SHA, "abcxxx")
			case "old-part":
				importSeed(t, src, "file", "abcxxx")
				importSeed(t, dst, "Library/one/file.part", "xxx")
				wrong = true
			case "bad-prefix":
				importSeed(t, src, "file", "abcdef")
				importSeed(t, dst, "Library/one/file.part", "xxx")
				wrong = true
			case "symlink":
				linked := importSeed(t, src, "wrong", "abcdef")
				link(linked, filepath.Join(src, "file"))
			case "directory-link":
				target := t.TempDir()
				importSeed(t, target, "file", "abcdef")
				link(target, filepath.Join(src, "torrent"))
			case "symlink-root":
				real := t.TempDir()
				importSeed(t, real, "file", "abcdef")
				src = filepath.Join(src, "link")
				link(real, src)
			case "symlink-output":
				importSeed(t, src, "file", "abcdef")
				link(t.TempDir(), lib)
			case "source-inside":
				src = filepath.Join(lib, "incoming")
				importSeed(t, src, "file", "abcdef")
			case "dest-inside":
				dst = filepath.Join(src, "drive")
				must(t, os.Mkdir(dst, 0700))
				lib = filepath.Join(dst, "Library")
				importSeed(t, src, "file", "abcdef")
			case "equal":
				src = lib
				importSeed(t, src, "file", "abcdef")
			case "overlap":
				src = dst
				importSeed(t, src, "file", "abcdef")
			case "cancelled":
				cancelCtx, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelCtx
				importSeed(t, src, "file", "abcdef")
			case "refused":
				importSeed(t, src, "file", "abcdef")
				must(t, importCommand(ctx, c, s, src, dst, bufio.NewReader(strings.NewReader("NO\n")), false))
				requireAbsent(t, lib)
				return
			case "locked":
				importSeed(t, src, "file", "abcdef")
				r, e := archiveRoot(dst, true)
				must(t, e)
				defer r.Close()
				lf, e := openRecord(r, ".sovereign.lock")
				must(t, e)
				defer lf.Close()
				must(t, lock(lf))
			}
			e := importCommand(ctx, c, s, src, dst, nil, true)
			if e == nil {
				t.Fatal("accepted unsafe import")
			}
			if mode == "cancelled" && !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
			requireAbsent(t, filepath.Join(lib, "one/file"))
			if wrong {
				requireImportData(t, filepath.Join(lib, "one/file.part"), "xxx")
			} else {
				requireAbsent(t, filepath.Join(lib, "one/file.part"))
			}
		})
	}
}

func TestImportCLI(t *testing.T) {
	c, _, _ := testSelection("local data")
	saved := packed
	t.Cleanup(func() { packed = saved })
	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	must(t, json.NewEncoder(w).Encode(c))
	must(t, w.Close())
	packed = zipped.Bytes()
	src, dst := t.TempDir(), t.TempDir()
	importSeed(t, src, "file", "local data")
	for _, args := range [][]string{
		{"import", "--only", "one"},
		{"import", "--from", src, "--only", "one", "--backup", dst},
		{"fetch", "--from", src, "--only", "one"},
		{"import", "--from", src, "--only", "unknown"},
	} {
		if e := run(t.Context(), append(args, "--dir", dst, "--yes"), nil); e == nil {
			t.Fatal("accepted invalid arguments", args)
		}
	}
	requireAbsent(t, filepath.Join(dst, "Library"))
	must(t, run(t.Context(), []string{"import", "--from", src, "--dir", dst, "--profile", "large", "--os", "linux"}, bufio.NewReader(strings.NewReader("IMPORT\n"))))
	requireImportData(t, filepath.Join(dst, "Library/one/file"), "local data")
	must(t, run(t.Context(), []string{"import", "--from", src, "--dir", dst, "--only", "one", "--yes"}, nil))
	must(t, run(t.Context(), []string{"verify", "--dir", dst, "--only", "one"}, nil))
}

func TestImportSourceChange(t *testing.T) {
	_, sel, f := testSelection("original")
	src, dst := t.TempDir(), t.TempDir()
	file := importSeed(t, src, "file", "original")
	part := importSeed(t, dst, "Library/one/file.part", "ori")
	root, e := os.OpenRoot(src)
	must(t, e)
	defer root.Close()
	matches, e := matchImports(t.Context(), root, sel)
	must(t, e)
	if len(matches) != 1 {
		t.Fatal("missing source match")
	}
	must(t, os.Rename(file, file+".old"))
	importSeed(t, src, "file", "replaced")
	r, e := archiveRoot(dst, false)
	must(t, e)
	defer r.Close()
	j, e := openJournal(r)
	must(t, e)
	defer j.out.Close()
	if _, e = transfer(t.Context(), r, matches[0], j, nil, new(progress), root); e == nil {
		t.Fatal("accepted replacement source")
	}
	requireAbsent(t, filepath.Join(dst, "Library", f.Path))
	requireImportData(t, file, "replaced")
	requireImportData(t, file+".old", "original")
	requireImportData(t, part, "ori")
}
