package main

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestPolicyHostBoundaries(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		allow bool
	}{
		{"https://huggingface.co/weights", false},
		{"https://cdn-lfs.HuGgInGfAcE.Co.:443/weights", false},
		{"https://cas-bridge.xethub.hf.co/a", false},
		{"https://api.huggingface.com/", false},
		{"https://hf.space/", false},
		{"https://hub.huggingfaceusercontent.com/", false},
		{"https://hf-mirror.com/", false},
		{"https://x.hf。co", false},
		{"https://huggingface.co@archive.invalid/", false},
		{"http://archive.invalid", false},
		{"https://archive.invalid/https://huggingface.co", true},
		{"https://archive.invalid/?src=huggingface.co", true},
		{"https://nothf.co/files", true},
		{"https://hf.co.example.invalid/files", true},
	} {
		u, e := url.Parse(tc.raw)
		must(t, e)
		if permittedURL(u, true) != tc.allow {
			t.Errorf("incorrect --no-hf policy for %s", tc.raw)
		}
	}
}

func TestPolicyOrderAndCounts(t *testing.T) {
	const a, b, c = "https://publisher.invalid/a", "https://mirror.invalid/b", "https://cdn.hf.co/c"
	selection := Selection{Files: []File{
		{Size: 4, URL: a, Mirrors: []string{b, c}},
		{Size: 6, URL: c, Mirrors: []string{a, b}},
		{Size: 10, URL: c},
	}}
	for _, p := range []struct {
		noHF, first bool
		want        [][]string
	}{
		{false, false, [][]string{{a, b, c}, {c, a, b}, {c}}},
		{true, false, [][]string{{a, b}, {a, b}, {}}},
		{true, true, [][]string{{b, a}, {a, b}, {}}},
		{false, true, [][]string{{b, c, a}, {a, b, c}, {c}}},
	} {
		n, size := selection.sourcePolicy(p.noHF, p.first)
		if p.noHF && (n != 1 || size != 10) || !p.noHF && (n != 0 || size != 0) {
			t.Fatalf("bad count %d (%d bytes)", n, size)
		}
		for i, f := range selection.Files {
			if got := f.endpoints(); !slices.Equal(got, p.want[i]) {
				t.Errorf("noHF=%t first=%t file=%d: got %v, want %v", p.noHF, p.first, i, got, p.want[i])
			}
		}
	}
}

func TestPolicyMagnetsRespectSelection(t *testing.T) {
	torrent := Torrent{Provider: "Sample", Name: "A+B &tr=unsafe", V1: strings.Repeat("a", 40), V2: strings.Repeat("b", 64)}
	other := Torrent{Provider: "Unselected", Name: "Extra", V1: strings.Repeat("c", 40)}
	g := Group{ID: "one", Sources: []Source{{Torrents: []Torrent{torrent, torrent}}, {Torrents: []Torrent{other}}}, Files: []File{
		{Source: 0, Tags: []string{"os:linux"}},
		{Source: 1, Tags: []string{"os:windows"}},
	}}
	s, err := (Selection{Groups: []Group{g}}).forSystems([]string{"linux"})
	must(t, err)
	var b bytes.Buffer
	must(t, s.showSources(&b, true))
	if strings.Count(b.String(), "\n") != 1 {
		t.Fatalf("expected a single selected magnet, got %q", b.String())
	}
	u, err := url.Parse(strings.TrimSpace(b.String()))
	must(t, err)
	q := u.Query()
	if u.Scheme != "magnet" || len(q) != 2 || q.Get("dn") != torrent.Name || !slices.Equal(q["xt"], []string{"urn:btih:" + torrent.V1, "urn:btmh:1220" + torrent.V2}) {
		t.Fatalf("wrong or unsafe magnet %q", b.String())
	}
	if err := (Selection{}).showSources(io.Discard, true); err == nil {
		t.Fatal("empty export was a success")
	}
}

type exportFailure struct{}

func (exportFailure) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestPolicyExportFailure(t *testing.T) {
	_, sel, _ := testSelection("a")
	sel.Groups[0].Sources[0].Torrents = []Torrent{{V1: strings.Repeat("b", 40)}}
	for _, magnets := range []bool{false, true} {
		if err := sel.showSources(exportFailure{}, magnets); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("write error lost, got %v", err)
		}
	}
}

func TestOfflineSourceGapList(t *testing.T) {
	s := Selection{Files: []File{
		{URL: "https://huggingface.co/demo/a", Path: "demo/a", Size: 18, SHA: "abc"},
		{URL: "https://hf.co/demo/b", Path: "demo/b", Size: 0},
		{URL: "https://cdn.hf.co/demo/c", Path: "demo/c", Size: 9, Mirrors: []string{"https://example.invalid/c"}},
	}}
	var out bytes.Buffer
	must(t, s.listGaps(&out))
	if out.String() != "abc  18  demo/a\n" {
		t.Fatal(out.String())
	}
	if s.Files[0].noHub {
		t.Fatal("read-only source query changed the selection")
	}
}
