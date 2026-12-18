package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"strconv"
	"strings"
)

// A durable boundary is written to the ledger only after the data reaches disk.
// On restart we re-hash the prefix from disk. Never deserialize untrusted hash state.
const checkpointBytes int64 = 64 << 20

type partialWriter struct {
	file       *os.File
	ledger     *os.File
	h          hash.Hash
	pos, saved int64
	id         string
}

func (w *partialWriter) commit() error {
	if err := w.file.Sync(); err != nil {
		return err
	}
	if w.ledger != nil && w.saved != w.pos {
		line := fmt.Sprintf("%s %d %x", w.id, w.pos, w.h.Sum(nil))
		if _, err := fmt.Fprintf(w.ledger, "%s %s\n", line, hexsum([]byte(line))); err != nil {
			return err
		}
		if err := w.ledger.Sync(); err != nil {
			return err
		}
	}
	w.saved = w.pos
	return nil
}

func (w *partialWriter) Write(b []byte) (int, error) {
	total := 0
	for len(b) > 0 {
		n, err := w.file.Write(b[:min(int64(len(b)), checkpointBytes-(w.pos-w.saved))])
		if n > 0 {
			w.h.Write(b[:n])
			w.pos += int64(n)
			total += n
			b = b[n:]
		}
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
		if w.pos-w.saved == checkpointBytes {
			if err := w.commit(); err != nil {
				return total, err
			}
		}
	}
	return total, nil
}

func resumeWriter(ctx context.Context, r *os.Root, partial string, file *os.File, f File, size int64) (*partialWriter, error) {
	w := &partialWriter{file: file, h: sha256.New(), id: f.SHA, saved: -1}
	name := partial + ".sov"
	st, err := inspect(r, name)
	if err != nil {
		return nil, err
	}
	if st == nil {
		// Keep compatibility with earlier releases and small unfinished downloads.
		if err := hashPrefix(ctx, file, w.h, size); err != nil {
			return nil, err
		}
		w.pos = size
		if f.Size < checkpointBytes {
			w.saved = w.pos
			return w, nil
		}
		ledger, err := r.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		w.ledger = ledger
		if err := w.commit(); err != nil {
			ledger.Close()
			return nil, err
		}
		return w, nil
	}
	if st.Size() > 32<<20 {
		return nil, errors.New("unexpected checkpoint length")
	}
	ledger, err := r.OpenFile(name, os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			ledger.Close()
		}
	}()
	info, err := ledger.Stat()
	if err != nil || !os.SameFile(info, st) || !singleLink(ledger) {
		return nil, errors.New("unsafe checkpoint file")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	var end int64
	scan := bufio.NewReader(ledger)
	for {
		raw, e := scan.ReadString('\n')
		if e == io.EOF {
			break
		} // a torn final record cannot advance a checkpoint
		if e != nil {
			return nil, e
		}
		parts := strings.Split(strings.TrimSuffix(raw, "\n"), " ")
		if len(parts) != 4 || parts[0] != w.id || hexsum([]byte(strings.Join(parts[:3], " "))) != parts[3] {
			break
		}
		n, e := strconv.ParseInt(parts[1], 10, 64)
		if e != nil || n <= w.saved || n > size || n > f.Size {
			break
		}
		if err := copyExactly(ctx, w.h, file, n-w.pos); err != nil {
			return nil, err
		}
		if fmt.Sprintf("%x", w.h.Sum(nil)) != parts[2] {
			w.h.Reset()
			if err := hashPrefix(ctx, file, w.h, w.pos); err != nil {
				return nil, err
			}
			break
		}
		w.saved = n
		w.pos = n
		end += int64(len(raw))
	}
	if w.saved < 0 {
		return nil, fmt.Errorf("checkpoint for %s is invalid or belongs to another file. Move its .part and .part.sov aside", f.Path)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if end != st.Size() {
		if err := ledger.Truncate(end); err != nil {
			return nil, err
		}
		if err := ledger.Sync(); err != nil {
			return nil, err
		}
	}
	if size > w.pos {
		if err := file.Truncate(w.pos); err != nil {
			return nil, err
		}
		if err := file.Sync(); err != nil {
			return nil, err
		}
		fmt.Printf("  Resuming %s at the last verified checkpoint, byte %d\n", f.Path, w.pos)
	}
	// Both handles allow truncation. Buffered reads can leave the ledger
	// beyond the last valid line, and Truncate does not move the cursor.
	if _, err := ledger.Seek(end, io.SeekStart); err != nil {
		return nil, err
	}
	if _, err := file.Seek(w.pos, io.SeekStart); err != nil {
		return nil, err
	}
	w.ledger = ledger
	keep = true
	return w, nil
}

// Close and remove only the ledger that this process authenticated and opened.
func (w *partialWriter) finish(r *os.Root, partial string) error {
	if w.ledger == nil {
		return nil
	}
	old, err := w.ledger.Stat()
	if err != nil {
		return err
	}
	if err = w.ledger.Close(); err != nil {
		return err
	}
	name := partial + ".sov"
	now, err := inspect(r, name)
	if err != nil || now == nil || !os.SameFile(old, now) {
		return errors.New("checkpoint changed while closing")
	}
	return r.Remove(name)
}

func copyExactly(ctx context.Context, dst io.Writer, src io.Reader, n int64) error {
	if n == 0 {
		return ctx.Err()
	}
	buf := make([]byte, min(n, 512*1024))
	for n > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		batch, err := io.ReadFull(src, buf[:min(n, int64(len(buf)))])
		if err != nil {
			return err
		}
		written, err := dst.Write(buf[:batch])
		if err != nil {
			return err
		}
		if written != batch {
			return io.ErrShortWrite
		}
		n -= int64(batch)
	}
	return ctx.Err()
}
