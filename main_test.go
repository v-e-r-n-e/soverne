//go:build !compact

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	parquet "github.com/parquet-go/parquet-go"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func catalogFixture(t *testing.T) *Catalog { t.Helper(); c, e := loadCatalog(); check(t, e); return c }
func TestSizes(t *testing.T) {
	c := catalogFixture(t)
	for k, v := range map[string]struct {
		bytes int64
		count int
	}{"trial": {842693403, 17}, "large": {914549400216, 1977}, "extra-large": {7654335167051, 7559}, "ultra": {23487042670715, 10669}} {
		s, e := c.selectGroups(k, nil)
		check(t, e)
		if s.Bytes != v.bytes || len(s.Files) != v.count {
			t.Fatalf("changed plan %s: %d %d", k, s.Bytes, len(s.Files))
		}
	}
}
func TestPlanIsOnlyAnAllowList(t *testing.T) {
	c := catalogFixture(t)
	name := filepath.Join(t.TempDir(), "plan")
	put := func(s string) { check(t, os.WriteFile(name, []byte(s), 0600)) }
	for _, arr := range [][]string{nil, {"first", "first"}, {"../../bad"}, {"missing"}, {""}} {
		b, e := json.Marshal(Plan{1, c.Hash, arr, nil})
		check(t, e)
		put(string(b))
		if _, e = c.readPlan(name); e == nil {
			t.Errorf("accepted %q", arr)
		}
	}
	b, e := json.Marshal(Plan{1, c.Hash, []string{"first", "readers"}, nil})
	check(t, e)
	for _, bad := range []string{string(b) + "true", strings.Replace(string(b), c.Hash, "fake", 1), strings.Replace(string(b), "{", `{"url":"https://example.org/",`, 1)} {
		put(bad)
		if _, e := c.readPlan(name); e == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	put(string(b))
	s, e := c.readPlan(name)
	check(t, e)
	if len(s.Groups) != 2 {
		t.Fatal("wrong plan")
	}
}
func TestDryRunAndRefusal(t *testing.T) {
	for _, cmd := range []string{"plan", "fetch"} {
		folder := t.TempDir()
		e := run(t.Context(), []string{cmd, "--only", "paperback", "--dir", folder}, bufio.NewReader(strings.NewReader("NO\n")))
		check(t, e)
		a, e := os.ReadDir(folder)
		check(t, e)
		if len(a) != 0 {
			t.Error("unexpected write")
		}
	}
}
func TestGuideAndChecksums(t *testing.T) {
	c := catalogFixture(t)
	r, e := archiveRoot(t.TempDir(), true)
	check(t, e)
	defer r.Close()
	for _, k := range []string{"trial", "trial", "ultra"} {
		s, e := c.selectGroups(k, nil)
		check(t, e)
		name, e := writeGuide(c, r, s)
		check(t, e)
		h, e := r.ReadFile(name)
		check(t, e)
		if bytes.Contains(h, []byte("#ZgotmplZ")) || !bytes.Contains(h, []byte(s.Files[0].SHA)) {
			t.Error("broken local guide")
		}
		if (name == "START.html") != (k == "trial") {
			t.Error("unexpected guide name")
		}
	}
}
func TestSingleFileGuide(t *testing.T) {
	if quantity(1, "collection") != "1 collection" || quantity(int64(2), "file") != "2 files" {
		t.Fatal("unexpected plan labels")
	}
	c := catalogFixture(t)
	s, err := c.selectGroups("", []string{"paperback"})
	check(t, err)
	r, err := archiveRoot(t.TempDir(), true)
	check(t, err)
	defer r.Close()
	name, err := writeGuide(c, r, s)
	check(t, err)
	page, err := r.ReadFile(name)
	check(t, err)
	if !bytes.Contains(page, []byte("1 file selected")) {
		t.Fatal("unexpected single-file guide")
	}
}

func TestExistingFileAndTraversal(t *testing.T) {
	dir := t.TempDir()
	r, e := archiveRoot(dir, true)
	check(t, e)
	defer r.Close()
	check(t, saveUnique(r, "old", []byte("local")))
	if saveUnique(r, "old", []byte("other")) == nil {
		t.Fatal("replaced file")
	}
	content, e := r.ReadFile("old")
	check(t, e)
	if string(content) != "local" {
		t.Fatal("changed file")
	}
	if e := os.Symlink(t.TempDir(), filepath.Join(dir, "Library", "sub")); e != nil {
		t.Skip("no symlinks")
	}
	if safeDirs(r, "sub/file", true) == nil {
		t.Fatal("followed a symlink")
	}
	if _, _, e := preflight(dir, Selection{Files: []File{{Path: "sub/secret"}}}); e == nil {
		t.Fatal("preflight missed unsafe directory")
	}
}

type mock func(*http.Request) (*http.Response, error)

func (m mock) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func response(status int, s string) *http.Response {
	return &http.Response{StatusCode: status, ContentLength: int64(len(s)), Body: io.NopCloser(strings.NewReader(s)), Header: make(http.Header)}
}
func transferFixture(t *testing.T) (*os.Root, File, *journal) {
	t.Helper()
	r, e := archiveRoot(t.TempDir(), true)
	check(t, e)
	t.Cleanup(func() { r.Close() })
	f := File{Path: "test/f", SHA: hexsum([]byte("abcdefg")), Size: 7, URL: "https://example.test/p"}
	check(t, safeDirs(r, f.Path, true))
	j, e := openJournal(r)
	check(t, e)
	t.Cleanup(func() { j.out.Close() })
	return r, f, j
}
func TestResumeAndExisting(t *testing.T) {
	for _, mode := range []string{"range", "full", "finished", "new"} {
		t.Run(mode, func(t *testing.T) {
			r, f, j := transferFixture(t)
			if mode != "new" {
				b := "abc"
				if mode == "finished" {
					b = "abcdefg"
				}
				check(t, r.WriteFile(f.Path+".part", []byte(b), 0600))
			}
			client := &http.Client{Transport: mock(func(req *http.Request) (*http.Response, error) {
				if mode == "finished" {
					t.Fatal("re-downloaded a complete partial file")
				}
				if mode != "new" && req.Header.Get("Range") != "bytes=3-" {
					t.Fatal("range missing")
				}
				if mode != "range" {
					return response(200, "abcdefg"), nil
				}
				reply := response(206, "defg")
				reply.Header.Set("Content-Range", "bytes 3-6/7")
				return reply, nil
			})}
			p := new(progress)
			cached, e := receive(t.Context(), r, f, j, client, p)
			check(t, e)
			if cached {
				t.Error("new data was cached")
			}
			check(t, checkLocal(t.Context(), r, f))
			check(t, j.mark(r, f, false))
			if _, e := r.Stat(f.Path + ".part"); !os.IsNotExist(e) {
				t.Error("partial file remains")
			}
			cached, e = receive(t.Context(), r, f, j, nil, p)
			check(t, e)
			if !cached {
				t.Error("missed verified file")
			}
			if mode == "range" && p.network.Load() != 4 {
				t.Error("unexpected bytes")
			}
			check(t, r.WriteFile(f.Path, []byte("1234567"), 0644))
			if checkLocal(t.Context(), r, f) == nil {
				t.Fatal("missed corruption")
			}
		})
	}
}
func TestRejectsWrongData(t *testing.T) {
	r, f, j := transferFixture(t)
	cl := &http.Client{Transport: mock(func(*http.Request) (*http.Response, error) { return response(200, "NOTREAL"), nil })}
	_, e := receive(t.Context(), r, f, j, cl, new(progress))
	if e == nil || !strings.Contains(e.Error(), "mismatch") {
		t.Fatal("expected hash failure", e)
	}
	if _, e = r.Stat(f.Path); !os.IsNotExist(e) {
		t.Fatal("bad bytes were published")
	}
}
func TestRejectsBadRangeAndInsecureRedirect(t *testing.T) {
	r, f, _ := transferFixture(t)
	handle, e := r.Create("blank")
	check(t, e)
	defer handle.Close()
	client := makeClient()
	client.Transport = mock(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/redirect") {
			reply := response(302, "")
			reply.Header.Set("Location", "http://example.test/insecure")
			return reply, nil
		}
		reply := response(206, "xxxx")
		reply.Header.Set("Content-Range", "bytes 2-5/7")
		return reply, nil
	})
	for _, u := range []string{f.URL, f.URL + "/redirect", "http://example.test/data"} {
		e = stream(t.Context(), client, u, f, handle, nil, 3, new(progress))
		if e == nil {
			t.Error("unsafe data accepted")
		}
	}
	if st, _ := handle.Stat(); st.Size() != 0 {
		t.Error("bytes written")
	}
}
func TestCancelKeepsPartial(t *testing.T) {
	r, f, j := transferFixture(t)
	check(t, r.WriteFile(f.Path+".part", []byte("ab"), 0600))
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, e := receive(ctx, r, f, j, nil, new(progress)); e == nil {
		t.Error("continued after cancel")
	}
	b, e := r.ReadFile(f.Path + ".part")
	check(t, e)
	if string(b) != "ab" {
		t.Error("partial file lost")
	}
}
func TestNoOverwriteOnWrongSize(t *testing.T) {
	dir := t.TempDir()
	r, e := archiveRoot(dir, true)
	check(t, e)
	defer r.Close()
	check(t, r.WriteFile("test", []byte("unchanged"), 0600))
	if _, _, err := preflight(dir, Selection{Bytes: 3, Files: []File{{Path: "test", Size: 3}}}); err == nil {
		t.Fatal("accepted conflicting file")
	}
}
func TestSparsePaperSearch(t *testing.T) {
	dir := t.TempDir()
	r, e := os.OpenRoot(dir)
	check(t, e)
	defer r.Close()
	var files []File
	for i := 1; i <= 4; i++ {
		path := fmt.Sprintf("p%d.parquet", i)
		id := fmt.Sprintf("1234.%04d", i)
		data := []byte("%PDF-1.4 hello")
		rows := []pdfRow{{id, 1, hexsum(data), data}, {id, 2, hexsum(data), data}}
		check(t, parquet.WriteFile(filepath.Join(dir, path), rows, parquet.MaxRowsPerRowGroup(1)))
		info, e := r.Stat(path)
		check(t, e)
		files = append(files, File{Path: path, Size: info.Size()})
	}
	output, e := locate(t.Context(), r, files, "1234.0002", true)
	check(t, e)
	if output.suffix != "v2.pdf" || string(output.data) != "%PDF-1.4 hello" {
		t.Error("did not find newest held PDF", output)
	}
	output, e = locate(t.Context(), r, files, "1234.9999", true)
	check(t, e)
	if output.suffix != "" {
		t.Fatal("wrong ID was returned")
	}
}
func TestSearchAbstract(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.parquet")
	check(t, parquet.WriteFile(path, []description{{"1904.0001", "Found result", "solar cells"}, {"1904.0002", "Other result", "unrelated"}}))
	f, e := os.Open(path)
	check(t, e)
	defer f.Close()
	st, _ := f.Stat()
	p, e := parquet.OpenFile(f, st.Size())
	check(t, e)
	var out bytes.Buffer
	check(t, search(t.Context(), p, "solar", true, 5, &out))
	if !strings.Contains(out.String(), "Found result") || strings.Contains(out.String(), "Other result") {
		t.Fatal(out.String())
	}
}
