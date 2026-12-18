package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"time"
)

var errNoOrigin = errors.New("no permitted HTTPS origin. Import this file locally or change the source options")

type serverError struct {
	code int
	wait time.Duration
}

func (e serverError) Error() string { return fmt.Sprintf("publisher returned HTTP %d", e.code) }
func consume(ctx context.Context, code int, length int64, cr, enc string, wait time.Duration, body io.Reader, f File, out io.Writer, h hash.Hash, position int64, p *progress, timeout *time.Timer) error {
	if enc != "" && enc != "identity" {
		return errors.New("unexpected content encoding")
	}
	remaining := f.Size - position
	switch code {
	case 206:
		expected := fmt.Sprintf("bytes %d-%d/%d", position, f.Size-1, f.Size)
		if cr != expected {
			return errors.New("publisher sent a different byte range")
		}
		if length >= 0 && length != remaining {
			return errors.New("partial size changed")
		}
	case 200:
		if length >= 0 && length != f.Size {
			return errors.New("published file size changed")
		}
	default:
		return serverError{code, wait}
	}

	buf := make([]byte, 512*1024)
	copyN := func(dst io.Writer, limit int64) error {
		for limit > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, e := body.Read(buf[:min(limit, int64(len(buf)))])
			if n > 0 {
				if timeout != nil {
					timeout.Reset(2 * time.Minute)
				}
				p.network.Add(int64(n))
				written, we := dst.Write(buf[:n])
				if we != nil {
					return we
				}
				if written != n {
					return io.ErrShortWrite
				}
				limit -= int64(n)
			}
			if e != nil {
				if e == io.EOF && limit == 0 {
					return nil
				}
				if e == io.EOF {
					return io.ErrUnexpectedEOF
				}
				return e
			}
		}
		return nil
	}
	if position > 0 && code == 200 {
		// Some publishers do not implement Range. Check the prefix before appending.
		before := sha256.New()
		if err := copyN(before, position); err != nil {
			return err
		}
		if !hashEqual(before, h) {
			return errors.New("saved partial file differs from the publisher. Move it aside to start over")
		}
	}
	if err := copyN(out, remaining); err != nil {
		return err
	}
	if length < 0 || timeout == nil {
		if n, end := io.ReadFull(body, buf[:1]); n != 0 || end != io.EOF {
			return errors.New("publisher sent unexpected extra data")
		}
	}
	return nil
}
func hashEqual(a, b hash.Hash) bool { return string(a.Sum(nil)) == string(b.Sum(nil)) }

func receive(ctx context.Context, r *os.Root, f File, log *journal, client *httpClient, p *progress) (bool, error) {
	return transfer(ctx, r, f, log, client, p, nil)
}
func transfer(ctx context.Context, r *os.Root, f File, log *journal, client *httpClient, p *progress, local *os.Root) (bool, error) {
	path := filepath.FromSlash(f.Path)
	if err := safeDirs(r, path, true); err != nil {
		return false, err
	}
	info, err := inspect(r, path)
	if err != nil {
		return false, err
	}
	if info != nil {
		if local == nil && log.matches(f, info) {
			return true, nil
		}
		err := checkLocal(ctx, r, f)
		if err != nil {
			return false, fmt.Errorf("existing file was left untouched. Move it aside and retry (%w)", err)
		}
		return false, nil
	}
	partial := path + ".part"
	st, err := inspect(r, partial)
	if err != nil {
		return false, err
	}
	// An empty file or a completed partial can be verified without any origin.
	targets := f.endpoints()
	offline := local == nil && len(targets) == 0
	if offline && f.Size > 0 && (st == nil || st.Size() < f.Size) {
		return false, errNoOrigin
	}
	// Windows append-only handles cannot truncate uncommitted bytes. The
	// library lock serializes writers. resumeWriter sets the write position.
	flags := os.O_RDWR
	if st == nil {
		flags |= os.O_CREATE | os.O_EXCL
	}
	out, err := r.OpenFile(partial, flags, 0644)
	if err != nil {
		return false, err
	}
	defer out.Close()
	if !singleLink(out) {
		return false, errors.New("refusing to append to a hard link")
	}
	actual, err := out.Stat()
	if err != nil {
		return false, err
	}
	if st != nil && !os.SameFile(st, actual) {
		return false, errors.New("partial file changed during opening")
	}
	pos := actual.Size()
	if pos > f.Size {
		return false, errors.New("partial file is too large")
	}
	w, err := resumeWriter(ctx, r, partial, out, f, pos)
	if err != nil {
		return false, err
	}
	if w.ledger != nil {
		defer w.ledger.Close()
	}
	h := w.h
	pos = w.pos
	for attempt := 0; pos < f.Size; attempt++ {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		// The ledger may have rolled back an uncommitted tail.
		if offline {
			return false, errNoOrigin
		}
		if attempt >= 6 {
			return false, errors.New("transfer retry limit reached")
		}
		if local != nil {
			err = readLocal(ctx, local, f, w, p)
		} else {
			err = stream(ctx, client, targets[attempt%len(targets)], f, w, h, pos, p)
		}
		if flushErr := w.commit(); flushErr != nil {
			return false, flushErr
		}
		now, e := out.Stat()
		if e != nil {
			return false, e
		}
		pos = now.Size()
		if pos != w.pos {
			return false, errors.New("partial length changed while saving")
		}
		if err == nil {
			if pos != f.Size {
				return false, errors.New("saved file length changed unexpectedly")
			}
			break
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if local != nil {
			return false, err
		}
		var pathErr *os.PathError
		if errors.As(err, &pathErr) || pos >= f.Size || attempt == 5 {
			return false, err
		}
		wait := time.Second << attempt
		var status serverError
		if errors.As(err, &status) {
			if (status.code == 401 || status.code == 403 || status.code == 404 || status.code == 410) && attempt+1 >= len(targets) {
				return false, err
			}
			if status.code == 429 {
				wait = max(wait, 30*time.Second)
			}
			wait = max(wait, status.wait)
		}
		fmt.Fprintf(os.Stderr, "  Retry in %s   %s   %v\n", wait.Round(time.Second), f.Path, err)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	if err = w.commit(); err != nil {
		return false, err
	}
	if err = out.Close(); err != nil {
		return false, err
	}
	got := fmt.Sprintf("%x", h.Sum(nil))
	if got == f.SHA {
		// Validate the stored bytes even if the transport hash was correct.
		back, err := r.Open(partial)
		if err != nil {
			return false, err
		}
		st, e := back.Stat()
		if e != nil || !os.SameFile(st, actual) || st.Size() != f.Size {
			back.Close()
			return false, errors.New("partial file changed before read-back")
		}
		got, err = digest(ctx, back, f.Size)
		back.Close()
		if err != nil {
			return false, err
		}
	}
	if err := w.finish(r, partial); err != nil {
		return false, err
	}
	if got != f.SHA {
		damaged := partial + ".rejected-" + got[:12]
		if old, e := inspect(r, damaged); old == nil && e == nil && r.Rename(partial, damaged) == nil {
			return false, fmt.Errorf("SHA-256 mismatch. Unverified bytes retained in %s", damaged)
		}
		return false, errors.New("SHA-256 mismatch. Move the .part file aside")
	}
	if current, err := inspect(r, path); err != nil || current != nil {
		return false, errors.New("destination appeared during transfer")
	}
	current, err := inspect(r, partial)
	if err != nil || current == nil || current.Size() != f.Size || !os.SameFile(actual, current) {
		return false, errors.New("partial file changed during transfer")
	}
	// Publishing with a hard link prevents a race with a concurrent creator.
	// Volumes such as exFAT support renames only.
	if err = r.Link(partial, path); err == nil {
		return false, r.Remove(partial)
	}
	if current, err := inspect(r, path); err != nil || current != nil {
		return false, errors.New("destination already exists")
	}
	return false, r.Rename(partial, path)
}
