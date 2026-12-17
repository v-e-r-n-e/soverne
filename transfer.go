package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

func makeClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DisableCompression = true
	tr.ResponseHeaderTimeout = 90 * time.Second
	tr.DialContext = (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, prior []*http.Request) error {
		if len(prior) >= 10 || req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("insecure or excessive redirects refused")
		}
		req.Header.Del("Referer")
		return nil
	}}
}

type serverError struct {
	code int
	wait time.Duration
}

func (e serverError) Error() string { return fmt.Sprintf("publisher returned HTTP %d", e.code) }
func pauseFor(retry string) time.Duration {
	if n, err := strconv.Atoi(retry); err == nil && n > 0 && n <= 86400 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(retry); err == nil && t.After(time.Now()) {
		return time.Until(t)
	}
	return 0
}

func stream(ctx context.Context, client *http.Client, target string, f File, out *os.File, h hash.Hash, position int64, p *progress) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	if req.URL.Scheme != "https" || req.URL.User != nil {
		return errors.New("only HTTPS publisher URLs are permitted")
	}
	req.Header.Set("User-Agent", "Sovereign/"+version+" (https://sovereign.verne.sh)")
	req.Header.Set("Accept-Encoding", "identity")
	if position > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", position))
	}
	resp, err := client.Do(req)
	if err != nil {
		var e *url.Error
		if errors.As(err, &e) {
			return fmt.Errorf("transfer failed (%w)", e.Err)
		}
		return err
	}
	defer resp.Body.Close()
	if enc := resp.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
		return errors.New("unexpected content encoding")
	}
	remaining := f.Size - position
	switch resp.StatusCode {
	case http.StatusPartialContent:
		expected := fmt.Sprintf("bytes %d-%d/%d", position, f.Size-1, f.Size)
		if resp.Header.Get("Content-Range") != expected {
			return errors.New("publisher sent a different byte range")
		}
		if resp.ContentLength >= 0 && resp.ContentLength != remaining {
			return errors.New("partial size changed")
		}
	case http.StatusOK:
		if resp.ContentLength >= 0 && resp.ContentLength != f.Size {
			return errors.New("published file size changed")
		}
	default:
		return serverError{resp.StatusCode, pauseFor(resp.Header.Get("Retry-After"))}
	}
	timeout := time.AfterFunc(2*time.Minute, cancel)
	defer timeout.Stop()
	buf := make([]byte, 512*1024)
	copyN := func(dst io.Writer, limit int64) error {
		for limit > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, e := resp.Body.Read(buf[:min(limit, int64(len(buf)))])
			if n > 0 {
				timeout.Reset(2 * time.Minute)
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
	if position > 0 && resp.StatusCode == http.StatusOK {
		// Some publishers do not implement Range. Check the prefix before appending.
		before := sha256.New()
		if err = copyN(before, position); err != nil {
			return err
		}
		if !hashEqual(before, h) {
			return errors.New("saved partial file differs from the publisher. Move it aside to start over")
		}
	}
	if err = copyN(io.MultiWriter(out, h), remaining); err != nil {
		return err
	}
	if resp.ContentLength < 0 {
		if n, end := io.ReadFull(resp.Body, buf[:1]); n != 0 || end != io.EOF {
			return errors.New("publisher sent unexpected extra data")
		}
	}
	return nil
}
func hashEqual(a, b hash.Hash) bool { return string(a.Sum(nil)) == string(b.Sum(nil)) }

func receive(ctx context.Context, r *os.Root, f File, log *journal, client *http.Client, p *progress) (bool, error) {
	path := filepath.FromSlash(f.Path)
	if err := safeDirs(r, path, true); err != nil {
		return false, err
	}
	info, err := inspect(r, path)
	if err != nil {
		return false, err
	}
	if info != nil {
		if log.matches(f, info) {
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
	flags := os.O_RDWR | os.O_APPEND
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
	h := sha256.New()
	if err = hashPrefix(ctx, out, h, pos); err != nil {
		return false, err
	}
	targets := append([]string{f.URL}, f.Mirrors...)
	for attempt := 0; pos < f.Size; attempt++ {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		if attempt >= 6 {
			return false, errors.New("transfer retry limit reached")
		}
		target := targets[attempt%len(targets)]
		err = stream(ctx, client, target, f, out, h, pos, p)
		now, e := out.Stat()
		if e != nil {
			return false, e
		}
		pos = now.Size()
		if err == nil {
			if pos != f.Size {
				return false, errors.New("saved file length changed unexpectedly")
			}
			break
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		_ = out.Sync()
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
	if err = out.Sync(); err != nil {
		return false, err
	}
	if err = out.Close(); err != nil {
		return false, err
	}
	got := fmt.Sprintf("%x", h.Sum(nil))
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
