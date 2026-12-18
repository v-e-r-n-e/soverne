//go:build !compact

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	parquet "github.com/parquet-go/parquet-go"
)

type listing struct {
	ID    string `parquet:"paper_id"`
	Title string `parquet:"title"`
}
type description struct {
	ID       string `parquet:"paper_id"`
	Title    string `parquet:"title"`
	Abstract string `parquet:"abstract"`
}
type paperRef struct {
	ID string `parquet:"paper_id"`
}
type pdfRef struct {
	ID      string `parquet:"paper_id"`
	Version int32  `parquet:"version"`
}
type textRow struct {
	ID   string `parquet:"paper_id"`
	Text string `parquet:"text"`
	SHA  string `parquet:"text_sha256"`
}
type pdfRow struct {
	ID      string `parquet:"paper_id"`
	Version int32  `parquet:"version"`
	SHA     string `parquet:"sha256"`
	Content []byte `parquet:"content"`
}

var idPattern = regexp.MustCompile(`^([0-9]{4}\.[0-9]{4,5}|[a-zA-Z][a-zA-Z.-]{0,35}/[0-9]{7})$`)

func openParquet(root *os.Root, f File) (*os.File, *parquet.File, error) {
	p := filepath.FromSlash(f.Path)
	h, err := root.Open(p)
	if err != nil {
		return nil, nil, err
	}
	info, err := h.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != f.Size {
		h.Close()
		return nil, nil, fmt.Errorf("unexpected file size or type for %s", f.Path)
	}
	pf, err := parquet.OpenFile(h, f.Size, parquet.SkipPageIndex(true), parquet.SkipBloomFilters(true))
	if err != nil {
		h.Close()
		return nil, nil, err
	}
	if pf.NumRows() == 0 || len(pf.RowGroups()) == 0 {
		h.Close()
		return nil, nil, errors.New("empty Parquet file")
	}
	return h, pf, nil
}
func bounds(pf *parquet.File, i int) (string, string) {
	for _, col := range pf.Metadata().RowGroups[i].Columns {
		m := col.MetaData
		if len(m.PathInSchema) == 1 && m.PathInSchema[0] == "paper_id" {
			return string(m.Statistics.MinValue), string(m.Statistics.MaxValue)
		}
	}
	return "", ""
}
func cleanText(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}
func matchesText(words []string, s string) bool {
	s = strings.ToLower(s)
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}
func scanGroup[T any](ctx context.Context, g parquet.RowGroup, visit func(int64, T) bool) (bool, error) {
	reader := parquet.NewGenericRowGroupReader[T](g)
	defer reader.Close()
	buf := make([]T, 256)
	var pos int64
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, err := reader.Read(buf)
		for _, v := range buf[:n] {
			if visit(pos, v) {
				return true, nil
			}
			pos++
		}
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if n == 0 {
			return false, io.ErrNoProgress
		}
	}
}
func rowAt[T any](g parquet.RowGroup, pos int64) (T, error) {
	var b [1]T
	reader := parquet.NewGenericRowGroupReader[T](g)
	defer reader.Close()
	if err := reader.SeekToRow(pos); err != nil {
		return b[0], err
	}
	if n, err := reader.Read(b[:]); n != 1 {
		return b[0], io.ErrUnexpectedEOF
	} else if err != nil && err != io.EOF {
		return b[0], err
	}
	return b[0], nil
}
func stored(c *Catalog, root *os.Root, id string) ([]File, error) {
	var files []File
	for _, g := range c.Groups {
		if g.ID != id {
			continue
		}
		for _, f := range g.Files {
			if !strings.HasSuffix(f.Path, ".parquet") {
				continue
			}
			info, err := inspect(root, f.Path)
			if err != nil {
				return nil, err
			}
			if info == nil {
				continue
			}
			if info.Size() != f.Size {
				return nil, fmt.Errorf("file changed at %s. Run verify", f.Path)
			}
			files = append(files, f)
		}
	}
	return files, nil
}
func search(ctx context.Context, pf *parquet.File, query string, abstract bool, limit int, out io.Writer) error {
	words := strings.Fields(strings.ToLower(query))
	found := 0
	for i, group := range pf.RowGroups() {
		if idPattern.MatchString(query) {
			lo, hi := bounds(pf, i)
			if lo != "" && hi != "" && (query < lo || query > hi) {
				continue
			}
		}
		show := func(id, title, summary string) bool {
			if matchesText(words, id+" "+title+" "+summary) {
				fmt.Fprintf(out, "%s   %s\n", cleanText(id), cleanText(title))
				if summary != "" {
					s := []rune(cleanText(summary))
					if len(s) > 480 {
						s = append(s[:480], '…')
					}
					fmt.Fprintln(out, "    "+string(s))
				}
				found++
			}
			return found >= limit
		}
		var stop bool
		var err error
		if abstract {
			stop, err = scanGroup(ctx, group, func(_ int64, d description) bool { return show(d.ID, d.Title, d.Abstract) })
		} else {
			stop, err = scanGroup(ctx, group, func(_ int64, d listing) bool { return show(d.ID, d.Title, "") })
		}
		if err != nil {
			return err
		}
		if stop {
			break
		}
	}
	if found == 0 {
		fmt.Fprintln(out, "No matches. Try fewer words or add --abstract before the search.")
	}
	if found == limit {
		fmt.Fprintln(out, "Result limit reached. Narrow the search or increase --limit.")
	}
	return nil
}

type payload struct {
	data   []byte
	suffix string
}

func extract(ctx context.Context, pf *parquet.File, query string, pdf bool) (payload, error) {
	var result payload
	var version int32
	var winning parquet.RowGroup
	var idx int64
	for i, g := range pf.RowGroups() {
		lo, hi := bounds(pf, i)
		if (lo != "" && query < lo) || (hi != "" && query > hi) {
			continue
		}
		if !pdf {
			ok, err := scanGroup(ctx, g, func(pos int64, d paperRef) bool {
				if d.ID != query {
					return false
				}
				idx = pos
				return true
			})
			if err != nil {
				return result, err
			}
			if ok {
				row, err := rowAt[textRow](g, idx)
				if err != nil {
					return result, err
				}
				b := []byte(row.Text)
				if row.ID != query || hexsum(b) != row.SHA {
					return result, errors.New("paper text failed its ID or SHA-256 check")
				}
				return payload{b, ".txt"}, nil
			}
		} else {
			_, err := scanGroup(ctx, g, func(pos int64, d pdfRef) bool {
				if d.ID == query && d.Version > version {
					winning = g
					idx = pos
					version = d.Version
				}
				return false
			})
			if err != nil {
				return result, err
			}
		}
	}
	if winning != nil {
		row, err := rowAt[pdfRow](winning, idx)
		if err != nil {
			return result, err
		}
		b := row.Content
		if row.ID != query || row.Version != version || hexsum(b) != row.SHA || !bytes.Contains(b[:min(1024, len(b))], []byte("%PDF-")) {
			return result, errors.New("paper failed its ID, PDF signature or SHA-256 check")
		}
		return payload{b, fmt.Sprintf("v%d.pdf", version)}, nil
	}
	return result, nil
}
func locate(ctx context.Context, r *os.Root, files []File, query string, pdf bool) (payload, error) {
	// PDF rows for each ID are consecutive and held in one shard. Read footer
	// statistics by bisection. Fall back to a scan when statistics are absent.
	if pdf {
		low, high := 0, len(files)
		for low < high {
			m := (low + high) / 2
			h, pf, err := openParquet(r, files[m])
			if err != nil {
				return payload{}, err
			}
			lo, _ := bounds(pf, 0)
			_, hi := bounds(pf, len(pf.RowGroups())-1)
			h.Close()
			if lo == "" || hi == "" {
				break
			}
			if query < lo {
				high = m
			} else if query > hi {
				low = m + 1
			} else {
				files = files[m : m+1]
				break
			}
		}
		if low >= high {
			return payload{}, nil
		}
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return payload{}, err
		}
		h, pf, err := openParquet(r, f)
		if err != nil {
			return payload{}, err
		}
		item, err := extract(ctx, pf, query, pdf)
		h.Close()
		if err != nil || item.suffix != "" {
			return item, err
		}
	}
	return payload{}, nil
}
func paperCommand(ctx context.Context, c *Catalog, dir, cmd, query string, abstract bool, limit int) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = errors.New("could not decode the local paper data. Run verify and check available RAM")
		}
	}()
	if query == "" {
		return errors.New("provide search terms or an arXiv ID")
	}
	root, err := archiveRoot(dir, false)
	if err != nil {
		return err
	}
	defer root.Close()
	if cmd == "papers" {
		files, err := stored(c, root, "paper-index")
		if err != nil {
			return err
		}
		if len(files) == 0 {
			files, err = stored(c, root, "paper-sample")
			if err != nil {
				return err
			}
			if len(files) == 0 {
				return errors.New("download the arXiv index or the trial sample first")
			}
			fmt.Println("Searching the local sample.")
		}
		h, pf, err := openParquet(root, files[0])
		if err != nil {
			return err
		}
		defer h.Close()
		return search(ctx, pf, query, abstract, limit, os.Stdout)
	}
	if !idPattern.MatchString(query) {
		return errors.New("use a paper ID without a version, such as 0707.3139 or hep-th/9901001")
	}
	files, err := stored(c, root, "paper-"+cmd)
	if err != nil {
		return err
	}
	if cmd == "text" {
		sample, err := stored(c, root, "paper-sample")
		if err != nil {
			return err
		}
		files = append(sample, files...)
	}
	if len(files) == 0 {
		return fmt.Errorf("no local %s files. Add the relevant paper collection", cmd)
	}
	item, err := locate(ctx, root, files, query, cmd == "pdf")
	if err != nil {
		return err
	}
	if item.suffix == "" {
		return errors.New("this ID has no match in the local files. Coverage and versions vary")
	}
	name := filepath.Join("Exports", strings.ReplaceAll(query, "/", "-")+item.suffix)
	if err = safeDirs(root, name, true); err != nil {
		return err
	}
	if err = saveUnique(root, name, item.data); err != nil {
		return err
	}
	fmt.Printf("Saved %s\n", filepath.Join(dir, "Library", name))
	return nil
}
