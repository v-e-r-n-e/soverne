package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"fmt"
	"html/template"
	"io"
	"os"
	"strconv"
)

//go:embed guide.html
var guide string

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
	var csvBuf, sums, html bytes.Buffer
	csvFile := csv.NewWriter(&csvBuf)
	csvFile.Write([]string{"path", "bytes", "sha256", "url", "source", "revision", "rights"})
	for _, g := range s.Groups {
		for _, f := range g.Files {
			sc := g.Sources[f.Source]
			csvFile.Write([]string{f.Path, strconv.FormatInt(f.Size, 10), f.SHA, f.URL, sc.URL, sc.Version, sc.Rights})
			fmt.Fprintf(&sums, "%s  %s\n", f.SHA, f.Path)
		}
	}
	csvFile.Flush()
	if err := csvFile.Error(); err != nil {
		return "", err
	}
	key := hexsum(append([]byte(c.Hash+version), sums.Bytes()...))[:12]
	sumFile := "SHA256-" + key + ".txt"
	table := "files-" + key + ".csv"
	if err := saveUnique(r, sumFile, sums.Bytes()); err != nil {
		return "", err
	}
	if err := saveUnique(r, table, csvBuf.Bytes()); err != nil {
		return "", err
	}
	tmpl, err := template.New("guide").Parse(guide)
	if err != nil {
		return "", err
	}
	err = tmpl.Execute(&html, struct {
		Edition, Table, SumFile, Used string
		Count                         int
		Groups                        []Group
	}{c.Edition, table, sumFile, human(s.Bytes), len(s.Files), s.Groups})
	if err != nil {
		return "", err
	}
	name := "START.html"
	if st, e := inspect(r, name); e != nil {
		return "", e
	} else if st != nil {
		if e := saveUnique(r, name, html.Bytes()); e == nil {
			return name, nil
		}
		name = "START-" + key + ".html"
	}
	return name, saveUnique(r, name, html.Bytes())
}
