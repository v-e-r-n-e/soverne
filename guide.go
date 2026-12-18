package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

//go:embed guide.html
var guide string

//go:embed serving.html
var serving string

func saveUnique(r *os.Root, path string, b []byte) error {
	st, err := inspect(r, path)
	if err != nil {
		return err
	}
	if st != nil {
		if st.Size() == int64(len(b)) {
			in, err := r.Open(path)
			if err != nil {
				return err
			}
			defer in.Close()
			body, err := io.ReadAll(io.LimitReader(in, int64(len(b))+1))
			if err == nil && bytes.Equal(body, b) {
				return nil
			}
		}
		return fmt.Errorf("%s already exists and differs. Move it aside to preserve it", path)
	}
	f, err := r.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	if n, err := f.Write(b); err != nil {
		return err
	} else if n != len(b) {
		return io.ErrShortWrite
	}
	if err = f.Sync(); err != nil {
		return err
	}
	return f.Close()
}
func writeGuide(c *Catalog, r *os.Root, s Selection) (string, error) {
	var csvBuf, sums bytes.Buffer
	locks := map[string][]string{}
	csvFile := csv.NewWriter(&csvBuf)
	csvFile.Write([]string{"path", "bytes", "sha256", "url", "source", "revision", "rights", "tags", "environments", "mirrors", "ipfs_cid", "magnets"})
	for _, g := range s.Groups {
		for _, f := range g.Files {
			sc := g.Sources[f.Source]
			var magnets []string
			for _, t := range sc.Torrents {
				magnets = append(magnets, t.magnet())
			}
			csvFile.Write([]string{f.Path, strconv.FormatInt(f.Size, 10), f.SHA, f.URL, sc.URL, sc.Version, sc.Rights, strings.Join(f.Tags, " "), strings.Join(f.Locks, " "), strings.Join(f.Mirrors, " "), f.CID, strings.Join(magnets, " ")})
			for _, id := range f.Locks {
				// Use paths to distinguish CPU and accelerator variants of the same version.
				locks[id] = append(locks[id], "./"+f.Path+" --hash=sha256:"+f.SHA+"  # "+f.Name)
			}
			fmt.Fprintf(&sums, "%s  %s\n", f.SHA, f.Path)
		}
	}
	csvFile.Flush()
	if err := csvFile.Error(); err != nil {
		return "", err
	}
	plan, err := json.MarshalIndent(s.plan(c), "", "  ")
	if err != nil {
		return "", err
	}
	key := hexsum(append([]byte(version), plan...))[:12]
	sumFile := "SHA256-" + key + ".txt"
	table := "files-" + key + ".csv"
	if err := saveUnique(r, sumFile, sums.Bytes()); err != nil {
		return "", err
	}
	if err := saveUnique(r, table, csvBuf.Bytes()); err != nil {
		return "", err
	}
	planFile := "plan-" + key + ".json"
	if err = saveUnique(r, planFile, append(plan, '\n')); err != nil {
		return "", err
	}
	var ids []string
	for id := range locks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var links strings.Builder
	for _, id := range ids {
		rows := locks[id]
		sort.Strings(rows)
		path := "environments-" + version + "/" + id + ".txt"
		if err := safeDirs(r, path, true); err != nil {
			return "", err
		}
		if err := saveUnique(r, path, []byte(strings.Join(rows, "\n")+"\n")); err != nil {
			return "", err
		}
		fmt.Fprintf(&links, "<li><a href=\"%s\">%s</a> · %d wheels</li>", html.EscapeString(path), html.EscapeString(id), len(rows))
	}
	if len(ids) > 0 {
		links.WriteString("</ul>")
	}
	// JSON's default HTML escaping protects the inline script from closing tags.
	// All other variable values go into text or quoted attributes as escaped text.
	groups, err := json.Marshal(s.Groups)
	if err != nil {
		return "", err
	}
	env := ""
	if len(ids) > 0 {
		env = "<p>Requirements for your systems</p><ul>" + links.String()
	}
	targets := s.Systems
	if len(targets) == 0 {
		targets = targetNames
	}
	systems, err := json.Marshal(targets)
	if err != nil {
		return "", err
	}
	view := strings.NewReplacer(
		"{{.Edition}}", html.EscapeString(c.Edition),
		"{{.Count}}", quantity(len(s.Files), "file"),
		"{{.Used}}", html.EscapeString(human(s.Bytes)),
		"{{.Table}}", table, "{{.SumFile}}", sumFile, "{{.Plan}}", planFile,
		"{{.Systems}}", string(systems), "{{.Groups}}", string(groups), "{{.Serving}}", serving, "{{.Environments}}", env,
	).Replace(guide)
	name := "START.html"
	if st, e := inspect(r, name); e != nil {
		return "", e
	} else if st != nil {
		if e := saveUnique(r, name, []byte(view)); e == nil {
			return name, nil
		}
		name = "START-" + key + ".html"
	}
	return name, saveUnique(r, name, []byte(view))
}
