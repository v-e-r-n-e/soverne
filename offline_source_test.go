package main

import (
	"fmt"
	"os"
	"testing"
)

func TestNoHFLocalFinalization(t *testing.T) {
	for _, mode := range []string{"complete", "empty", "incomplete", "missing", "checkpoint", "damaged"} {
		t.Run(mode, func(t *testing.T) {
			data := "abc"
			if mode == "empty" {
				data = ""
			}
			_, sel, f := testSelection(data)
			f.URL, f.noHub = "https://huggingface.co/stub", true
			sel.Files[0] = f
			missing, size := sel.sourcePolicy(true, false)
			if (missing == 0) != (f.Size == 0) || size != f.Size {
				t.Fatal("bad count of unavailable bytes")
			}
			r, err := archiveRoot(t.TempDir(), true)
			must(t, err)
			defer r.Close()
			must(t, safeDirs(r, f.Path, true))
			j, err := openJournal(r)
			must(t, err)
			defer j.out.Close()
			part := f.Path + ".part"
			switch mode {
			case "complete":
				must(t, r.WriteFile(part, []byte(data), 0600))
			case "damaged":
				must(t, r.WriteFile(part, []byte("xyz"), 0600))
			case "incomplete":
				must(t, r.WriteFile(part, []byte("ab"), 0600))
			case "checkpoint":
				must(t, r.WriteFile(part, []byte(data), 0600))
				line := fmt.Sprintf("%s 2 %s", f.SHA, hexsum([]byte("ab")))
				must(t, r.WriteFile(part+".sov", []byte(line+" "+hexsum([]byte(line))+"\n"), 0600))
			}
			p := new(progress)
			_, err = receive(t.Context(), r, f, j, nil, p)
			if p.network.Load() != 0 {
				t.Fatal("unexpected transfer")
			}
			if mode == "complete" || mode == "empty" {
				must(t, err)
				must(t, checkLocal(t.Context(), r, f))
				return
			}
			if err == nil {
				t.Fatal("invalid file finalized")
			}
			if _, err := r.Stat(f.Path); !os.IsNotExist(err) {
				t.Fatalf("invalid file published: %v", err)
			}
			if mode == "missing" {
				if _, err := r.Stat(part); !os.IsNotExist(err) {
					t.Fatal("created a partial for an unavailable file")
				}
			}
			if mode == "incomplete" {
				if b, err := r.ReadFile(part); err != nil || string(b) != "ab" {
					t.Fatal("lost saved bytes")
				}
			}
		})
	}
}

func TestImportCIDName(t *testing.T) {
	_, sel, _ := testSelection("abc")
	cid := "bafkreif2pall7dybz7vecqka3zo24irdwabwdi4wc55jznaq75q7eaavvu" // raw CIDv1 of abc
	sel.Files[0].CID = cid
	for _, data := range []string{"xyz", "abc"} {
		src := t.TempDir()
		importSeed(t, src, cid, data)
		root, err := os.OpenRoot(src)
		must(t, err)
		matches, err := matchImports(t.Context(), root, sel)
		root.Close()
		must(t, err)
		if (len(matches) == 1) != (data == "abc") {
			t.Fatalf("CID import with %q matched %d files", data, len(matches))
		}
	}
}
