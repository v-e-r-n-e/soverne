package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const reserve int64 = 128 * 1024 * 1024

func archiveRoot(dir string, create bool) (*os.Root, error) {
	base, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	if create {
		err = base.Mkdir("Library", 0755)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	st, err := base.Lstat("Library")
	if err != nil {
		return nil, err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("Library must be a real directory")
	}
	return base.OpenRoot("Library")
}
func inspect(root *os.Root, p string) (os.FileInfo, error) {
	info, err := root.Lstat(filepath.FromSlash(p))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("unsafe or non-regular file at %s", p)
	}
	return info, nil
}
func safeDirs(r *os.Root, p string, create bool) error {
	path := "."
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(p)), "/") {
		if part == "." {
			continue
		}
		path = filepath.Join(path, part)
		st, err := r.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			if !create {
				return nil
			}
			err = r.Mkdir(path, 0755)
			if err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
			st, err = r.Lstat(path)
		}
		if err != nil {
			return err
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe directory at %s", path)
		}
	}
	return nil
}
func allocated(n, unit int64) int64 {
	return (n + unit - 1) / unit * unit
}

func preflight(dir string, sel Selection) (int64, int64, error) {
	free, unit, err := spaceInfo(dir)
	if err != nil {
		return 0, 0, err
	}
	if smallFilesOnly(dir) {
		for _, f := range sel.Files {
			if f.Size >= 1<<32 {
				return 0, free, errors.New("this filesystem has a 4 GiB file limit. Choose an existing exFAT, APFS, NTFS or ext4 volume")
			}
		}
	}
	var need int64
	for _, f := range sel.Files {
		need += allocated(f.Size, unit)
	}
	r, err := archiveRoot(dir, false)
	if errors.Is(err, fs.ErrNotExist) {
		return need, free, nil
	}
	if err != nil {
		return 0, 0, err
	}
	defer r.Close()
	seen := map[string]bool{}
	for _, f := range sel.Files {
		parent := filepath.Dir(f.Path)
		if !seen[parent] {
			if err := safeDirs(r, f.Path, false); err != nil {
				return 0, 0, err
			}
			seen[parent] = true
		}
		st, err := inspect(r, f.Path)
		if err != nil {
			return 0, 0, err
		}
		if st != nil {
			if st.Size() != f.Size {
				return 0, 0, fmt.Errorf("%s has a different size. Move it aside first", f.Path)
			}
			need -= allocated(st.Size(), unit)
			continue
		}
		st, err = inspect(r, f.Path+".part")
		if err != nil {
			return 0, 0, err
		}
		if st != nil {
			if st.Size() > f.Size {
				return 0, 0, fmt.Errorf("oversized partial file for %s. Move it aside first", f.Path)
			}
			need -= allocated(st.Size(), unit)
		}
	}
	return need, free, nil
}
func digest(ctx context.Context, file *os.File, n int64) (string, error) {
	h := sha256.New()
	if err := hashPrefix(ctx, file, h, n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func hashPrefix(ctx context.Context, file *os.File, h io.Writer, n int64) error {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 512*1024)
	for n > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		k, err := io.ReadFull(file, buf[:min(int64(len(buf)), n)])
		if err != nil {
			return err
		}
		if _, err = h.Write(buf[:k]); err != nil {
			return err
		}
		n -= int64(k)
	}
	return nil
}

func checkLocal(ctx context.Context, r *os.Root, f File) error {
	file, err := r.Open(filepath.FromSlash(f.Path))
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != f.Size {
		return errors.New("unexpected size or file type")
	}
	actual, err := digest(ctx, file, f.Size)
	if err != nil {
		return err
	}
	if actual != f.SHA {
		return errors.New("SHA-256 mismatch")
	}
	return nil
}
func verifyLocal(ctx context.Context, dir string, sel Selection) error {
	r, err := archiveRoot(dir, false)
	if err != nil {
		return err
	}
	defer r.Close()
	bad := 0
	var total int64
	last := time.Now()
	for i, f := range sel.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := safeDirs(r, f.Path, false)
		if err == nil {
			_, err = inspect(r, f.Path)
		}
		if err == nil {
			err = checkLocal(ctx, r, f)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "CHECK FAILED  %s   %v\n", f.Path, err)
			bad++
		} else {
			total += f.Size
		}
		if time.Since(last) > 5*time.Second || i == len(sel.Files)-1 {
			fmt.Printf("  Verified %s  •  %d of %s checked\n", human(total), i+1, quantity(len(sel.Files), "file"))
			last = time.Now()
		}
	}
	if bad > 0 {
		return fmt.Errorf("%s missing or damaged. Move damaged files aside and rerun fetch", quantity(bad, "file"))
	}
	fmt.Println("Every selected file matches the catalog.")
	return nil
}

type stamp struct {
	Path     string `json:"path"`
	Hash     string `json:"sha256"`
	Size     int64  `json:"size"`
	Modified int64  `json:"mtime"`
	Checksum string `json:"record,omitempty"`
}

func (s stamp) checksum() string {
	s.Checksum = ""
	line, _ := json.Marshal(s)
	return hexsum(line)
}

type journal struct {
	mu      sync.Mutex
	records map[string]stamp
	out     *os.File
}

func openRecord(r *os.Root, name string) (*os.File, error) {
	if _, err := inspect(r, name); err != nil {
		return nil, err
	}
	f, err := r.OpenFile(name, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	if !singleLink(f) {
		f.Close()
		return nil, fmt.Errorf("unexpected links to %s", name)
	}
	return f, nil
}
func openJournal(r *os.Root) (*journal, error) {
	f, err := openRecord(r, ".sovereign-verified.jsonl")
	if err != nil {
		return nil, err
	}
	j := &journal{records: make(map[string]stamp), out: f}
	// A torn record must neither count as verified nor swallow the next append.
	// Old records without a checksum are safe to miss and recheck on disk.
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			// Drain an oversized line without allocating an unbounded buffer.
			for err == bufio.ErrBufferFull {
				line, err = reader.ReadSlice('\n')
			}
			if err == nil {
				continue
			}
		}
		if err == io.EOF {
			if len(line) > 0 {
				if _, err := f.WriteString("\n"); err != nil {
					f.Close()
					return nil, err
				}
			}
			break
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		var s stamp
		if json.Unmarshal(line, &s) == nil && s.Checksum == s.checksum() {
			j.records[s.Path] = s
		}
	}
	return j, nil
}
func (j *journal) mark(r *os.Root, f File, cached bool) error {
	if cached {
		return nil
	}
	info, err := inspect(r, f.Path)
	if err != nil {
		return err
	}
	if info == nil || info.Size() != f.Size {
		return fmt.Errorf("file changed after transfer")
	}
	entry := stamp{Path: f.Path, Hash: f.SHA, Size: f.Size, Modified: info.ModTime().UnixNano()}
	entry.Checksum = entry.checksum()
	j.mu.Lock()
	defer j.mu.Unlock()
	if err = json.NewEncoder(j.out).Encode(entry); err != nil {
		return err
	}
	j.records[f.Path] = entry
	return j.out.Sync()
}
func (j *journal) matches(f File, st os.FileInfo) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	s, ok := j.records[f.Path]
	return ok && s.Hash == f.SHA && s.Size == st.Size() && st.Size() == f.Size && s.Modified == st.ModTime().UnixNano()
}

type progress struct {
	network, doneBytes, completed, failed, skipped atomic.Int64
}

func (p *progress) report(ctx context.Context, sel Selection) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	prev, at := int64(0), time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			n := p.network.Load()
			fmt.Printf("  %d/%d ready   %s complete   %s received   %s/s   %d failed\n", p.completed.Load(), len(sel.Files), human(p.doneBytes.Load()), human(n), human(int64(float64(n-prev)/now.Sub(at).Seconds())), p.failed.Load())
			prev, at = n, now
		}
	}
}
func fetch(ctx context.Context, c *Catalog, dir string, sel Selection, workers int, backup string) error {
	r, err := archiveRoot(dir, true)
	if err != nil {
		return err
	}
	defer r.Close()
	lockfile, err := openRecord(r, ".sovereign.lock")
	if err != nil {
		return err
	}
	defer lockfile.Close()
	if err = lock(lockfile); err != nil {
		return err
	}
	need, free, err := preflight(dir, sel)
	if err != nil {
		return err
	}
	if free < need+reserve {
		return errors.New("free space changed. Check the drive and try again")
	}
	log, err := openJournal(r)
	if err != nil {
		return err
	}
	defer log.out.Close()
	where, err := writeGuide(c, r, sel)
	if err != nil {
		return err
	}
	fmt.Printf("\nOffline guide   %s\n\n", filepath.Join(dir, "Library", where))
	var extra *backupJob
	if backup != "" {
		extra, err = beginBackup(ctx, c, r, backup, sel)
		if err != nil {
			return err
		}
	}
	p := new(progress)
	workerCtx, stop := context.WithCancel(ctx)
	defer stop()
	client := makeClient()
	defer client.CloseIdleConnections()
	q := make(chan File)
	go p.report(workerCtx, sel)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for f := range q {
				if workerCtx.Err() != nil {
					return
				}
				cached, err := receive(workerCtx, r, f, log, client, p)
				if err == nil {
					err = log.mark(r, f, cached)
				}
				if err != nil {
					if workerCtx.Err() != nil {
						return
					}
					p.failed.Add(1)
					fmt.Fprintf(os.Stderr, "FAILED  %s   %v\n", f.Path, err)
					var disk *os.PathError
					if errors.As(err, &disk) {
						stop()
						return
					}
					continue
				}
				if extra != nil {
					extra.jobs <- f
				}
				if cached {
					p.skipped.Add(1)
				}
				n := p.completed.Add(1)
				p.doneBytes.Add(f.Size)
				if (!cached && (f.Size >= 250000000 || n < 12)) || n%250 == 0 {
					fmt.Printf("  [%d/%d]  %s  %s\n", n, len(sel.Files), human(f.Size), f.Path)
				}
			}
		})
	}
send:
	for _, f := range sel.Files {
		select {
		case q <- f:
		case <-workerCtx.Done():
			break send
		}
	}
	close(q)
	wg.Wait()
	var copyError error
	if extra != nil {
		copyError = extra.finish()
	}
	fmt.Printf("\n%d of %d ready. %d reused from the verification log. %s received.\n", p.completed.Load(), len(sel.Files), p.skipped.Load(), human(p.network.Load()))
	if ctx.Err() != nil {
		return errors.New("paused. Run the same command again to resume")
	}
	if p.failed.Load() > 0 || p.completed.Load() != int64(len(sel.Files)) {
		return errors.Join(fmt.Errorf("%d failures. Check the messages above and rerun fetch to resume", p.failed.Load()), copyError)
	}
	if copyError != nil {
		return fmt.Errorf("primary library is complete. Rerun backup --to with the same folder to continue the second copy: %w", copyError)
	}
	fmt.Printf("Ready. Open Library/%s and run verify to reread the files from disk.\n", where)
	return nil
}
