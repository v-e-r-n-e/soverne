package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// Re-check folder identity after confirmation. A mount may have disappeared
// while the prompt was open, exposing a different folder at the same path.
func watchFolders(paths ...string) (func() error, error) {
	before := map[string]os.FileInfo{}
	for _, path := range paths {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("check the drive at %s", path)
		}
		before[path] = info
	}
	return func() error {
		for path, previous := range before {
			now, err := os.Stat(path)
			if err != nil || !os.SameFile(now, previous) {
				return fmt.Errorf("folder changed while waiting for confirmation. Check the drive at %s", path)
			}
		}
		return nil
	}, nil
}

func copyPreflight(src, dst string, sel Selection, other int64) error {
	if src == "" || dst == "" {
		return errors.New("backup needs --to PATH and restore needs --from PATH. Both folders must already exist")
	}
	paths := []string{src, dst}
	for i, p := range paths {
		abs, e := filepath.Abs(p)
		if e != nil {
			return e
		}
		if paths[i], e = filepath.EvalSymlinks(abs); e != nil {
			return e
		}
		if info, e := os.Stat(paths[i]); e != nil || !info.IsDir() {
			return fmt.Errorf("check the drive at %s", p)
		}
	}
	for i, p := range paths {
		first, _ := os.Stat(p)
		otherPath := paths[1-i]
		for {
			here, err := os.Stat(otherPath)
			if err != nil {
				return err
			}
			if os.SameFile(first, here) {
				return errors.New("choose separate folders. The source and destination must not overlap")
			}
			up := filepath.Dir(otherPath)
			if up == otherPath {
				break
			}
			otherPath = up
		}
	}
	need, free, err := preflight(dst, sel)
	if err != nil {
		return err
	}
	fmt.Printf("  From   %s\n  To     %s\n  Copy   %s remaining • %s free\n", filepath.Join(paths[0], "Library"), filepath.Join(paths[1], "Library"), human(need), human(free))
	same, err := sameDevice(paths[0], paths[1])
	if err != nil {
		return err
	}
	if same {
		fmt.Println("  Warning: These folders use the same volume. A drive failure could destroy both copies.")
		need += other
	}
	if free < need+reserve {
		return errors.New("insufficient space for a second copy")
	}
	return nil
}

// A local transfer can read only the selected catalog path. It has no HTTP fallback.
func readLocal(ctx context.Context, r *os.Root, f File, w *partialWriter, p *progress) error {
	if err := safeDirs(r, f.Path, false); err != nil {
		return err
	}
	st, err := inspect(r, f.Path)
	if err != nil {
		return err
	}
	if st == nil || st.Size() != f.Size {
		return fmt.Errorf("missing or incomplete source %s", f.Path)
	}
	source, err := r.Open(filepath.FromSlash(f.Path))
	if err != nil {
		return err
	}
	defer source.Close()
	cur, err := source.Stat()
	if err != nil || !os.SameFile(st, cur) || !cur.Mode().IsRegular() {
		return errors.New("source file changed")
	}
	if _, err := source.Seek(w.pos, io.SeekStart); err != nil {
		return err
	}
	offset := w.pos
	err = copyExactly(ctx, w, source, f.Size-w.pos)
	p.network.Add(w.pos - offset)
	return err
}

type backupJob struct {
	jobs   chan File
	done   chan error
	copied atomic.Int64
}

func beginBackup(ctx context.Context, c *Catalog, src *os.Root, dst string, sel Selection) (*backupJob, error) {
	root, err := archiveRoot(dst, true)
	if err != nil {
		return nil, err
	}
	setup := true
	defer func() {
		if setup {
			root.Close()
		}
	}()
	lf, err := openRecord(root, ".sovereign.lock")
	if err != nil {
		return nil, err
	}
	defer func() {
		if setup {
			lf.Close()
		}
	}()
	if err = lock(lf); err != nil {
		return nil, err
	}
	// Re-check after opening and locking. No writes are made to the source.
	old, e1 := src.Stat(".")
	fresh, e2 := root.Stat(".")
	if e1 != nil || e2 != nil || os.SameFile(old, fresh) {
		return nil, errors.New("the copy would overlap the source")
	}
	need, free, err := preflight(dst, sel)
	if err != nil {
		return nil, err
	}
	if free < need+reserve {
		return nil, errors.New("not enough space at the second location")
	}
	log, err := openJournal(root)
	if err != nil {
		return nil, err
	}
	defer func() {
		if setup {
			log.out.Close()
		}
	}()
	guide, err := writeGuide(c, root, sel)
	if err != nil {
		return nil, err
	}
	fmt.Printf("  Copy guide   %s\n", filepath.Join(dst, "Library", guide))
	// A slow or disconnected backup disk must not stall verified primary transfers.
	job := &backupJob{jobs: make(chan File, len(sel.Files)), done: make(chan error, 1)}
	setup = false
	go func() {
		result := func() error {
			defer root.Close()
			defer lf.Close()
			defer log.out.Close()
			p := new(progress)
			failures := 0
			for f := range job.jobs {
				if err := ctx.Err(); err != nil {
					return err
				}
				// Always check existing destinations by content, even on a journal hit.
				_, err := transfer(ctx, root, f, log, nil, p, src)
				if err == nil {
					err = log.mark(root, f, false)
				}
				if err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					failures++
					fmt.Fprintf(os.Stderr, "COPY FAILED  %s  %v\n", f.Path, err)
					var disk *os.PathError
					if errors.As(err, &disk) {
						return fmt.Errorf("second copy stopped after a filesystem error: %w", err)
					}
					continue
				}
				n := job.copied.Add(1)
				if n < 5 || n%100 == 0 || f.Size > 1e9 {
					fmt.Printf("  Copied and checked %d/%d   %s\n", n, len(sel.Files), f.Path)
				}
			}
			if failures != 0 || job.copied.Load() != int64(len(sel.Files)) {
				return fmt.Errorf("incomplete second copy. Verified %d of %s", job.copied.Load(), quantity(len(sel.Files), "file"))
			}
			return nil
		}()
		job.done <- result
	}()
	return job, nil
}
func (b *backupJob) finish() error {
	close(b.jobs)
	err := <-b.done
	if err == nil {
		fmt.Printf("Copy complete. %s checked at the destination.\n", quantity(b.copied.Load(), "file"))
	}
	return err
}

func localCommand(ctx context.Context, c *Catalog, sel Selection, src, dst, action string, input *bufio.Reader, yes bool) error {
	fmt.Printf("\nOffline %s • %s • %s\n", action, quantity(len(sel.Files), "selected file"), human(sel.Bytes))
	checkDrives, err := watchFolders(src, dst)
	if err != nil {
		return err
	}
	if err := copyPreflight(src, dst, sel, 0); err != nil {
		return err
	}
	r, err := archiveRoot(src, false)
	if err != nil {
		return err
	}
	defer r.Close()
	if !yes {
		prompt := strings.ToUpper(action)
		fmt.Printf("Only selected library files and recovery metadata will be copied. No deletions.\nType %s to proceed > ", prompt)
		a, err := input.ReadString('\n')
		if err != nil || strings.TrimSpace(a) != prompt {
			fmt.Println("Cancelled. No files written.")
			return nil
		}
	}
	if err := checkDrives(); err != nil {
		return err
	}
	job, err := beginBackup(ctx, c, r, dst, sel)
	if err != nil {
		return err
	}
	for _, f := range sel.Files {
		if ctx.Err() != nil {
			break
		}
		job.jobs <- f
	}
	if err := job.finish(); err != nil {
		return err
	}
	return ctx.Err()
}

func status(ctx context.Context, dir string, sel Selection) error {
	r, err := archiveRoot(dir, false)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var complete, partial, missing int
	var saved int64
	if r != nil {
		defer r.Close()
	}
	for _, f := range sel.Files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r == nil {
			missing++
			continue
		}
		if err := safeDirs(r, f.Path, false); err != nil {
			return err
		}
		st, err := inspect(r, f.Path)
		if err != nil {
			return err
		}
		if st != nil {
			if st.Size() != f.Size {
				return fmt.Errorf("unexpected size for %s", f.Path)
			}
			saved += st.Size()
			complete++
			continue
		}
		st, err = inspect(r, f.Path+".part")
		if err != nil {
			return err
		}
		if st != nil {
			if st.Size() > f.Size {
				return fmt.Errorf("oversized partial for %s", f.Path)
			}
			saved += st.Size()
			partial++
		} else {
			missing++
		}
	}
	fmt.Printf("%d complete by size, %d partial, %d missing\n%s saved • %s remaining\nUse verify to check contents. Resume rechecks saved prefixes.\n", complete, partial, missing, human(saved), human(sel.Bytes-saved))
	return nil
}
