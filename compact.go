//go:build compact

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const buildDescription = "Compact downloader • requires system curl for HTTPS. Backup, restore and verification work offline. Use the full program for papers."

type httpClient struct{}

func makeClient() *httpClient             { return &httpClient{} }
func (*httpClient) CloseIdleConnections() {}
func paperCommand(context.Context, *Catalog, string, string, string, bool, int) error {
	return errors.New("paper search and export are available in the full program from the recovery pack")
}

// curl handles only HTTPS. The common transfer code checks Content-Range,
// response length, saved prefix, checkpoint boundaries and both hashes.
func stream(ctx context.Context, client *httpClient, target string, f File, out io.Writer, h hash.Hash, position int64, p *progress) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" {
		return errors.New("only HTTPS publisher URLs are permitted")
	}
	path, err := systemCurl()
	if err != nil {
		return err
	}
	args := []string{"-q", "--globoff", "--silent", "--location", "--max-redirs", "9", "--proto", "=https", "--proto-redir", "=https",
		"--connect-timeout", "30", "--speed-limit", "1", "--speed-time", "120", "--max-filesize", strconv.FormatInt(f.Size, 10),
		"--include", "--suppress-connect-headers", "--user-agent", "Sovereign/" + version + " (https://sovereign.verne.sh)",
		"--header", "Accept-Encoding: identity"}
	if position > 0 {
		args = append(args, "--range", strconv.FormatInt(position, 10)+"-")
	}
	args = append(args, "--url", target)
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(child, path, args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	// No shell and no publisher-controlled diagnostic text or signed URLs in logs.
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("cannot start system curl. Use the full program (%w)", err)
	}
	err = curlBody(ctx, pipe, f, out, h, position, p)
	if err != nil {
		cancel()
	}
	exit := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if exit != nil && errors.Is(err, io.EOF) {
			return fmt.Errorf("system curl failed (%v). Check the connection or use the full program", exit)
		}
		return err
	}
	if exit != nil {
		return fmt.Errorf("system curl failed (%v)", exit)
	}
	return nil
}

func curlBody(ctx context.Context, src io.Reader, f File, out io.Writer, h hash.Hash, pos int64, p *progress) error {
	reader := bufio.NewReaderSize(src, 128<<10)
	line := func() (string, error) {
		b, e := reader.ReadSlice('\n')
		if e != nil {
			return "", e
		}
		return strings.TrimRight(string(b), "\r\n"), nil
	}
	for count := 0; count < 20; count++ {
		s, e := line()
		if e != nil {
			return e
		}
		parts := strings.Fields(s)
		if len(parts) < 2 || !strings.HasPrefix(parts[0], "HTTP/") {
			return errors.New("unexpected system curl response")
		}
		code, e := strconv.Atoi(parts[1])
		if e != nil || code < 100 || code > 599 {
			return errors.New("invalid HTTP status")
		}
		heads := map[string]string{}
		for size := 0; ; {
			s, e = line()
			if e != nil {
				return e
			}
			if s == "" {
				break
			}
			size += len(s)
			if size > 1<<20 {
				return errors.New("oversized HTTPS headers")
			}
			k, v, ok := strings.Cut(s, ":")
			if !ok {
				return errors.New("malformed HTTPS header")
			}
			k = strings.ToLower(k)
			switch k {
			case "content-range", "content-length", "content-encoding", "retry-after":
				if _, ok := heads[k]; ok {
					return errors.New("duplicate response header")
				}
				heads[k] = strings.TrimSpace(v)
			}
		}
		if code < 200 || code == 301 || code == 302 || code == 303 || code == 307 || code == 308 {
			continue
		}
		var length int64 = -1
		if n, ok := heads["content-length"]; ok {
			length, e = strconv.ParseInt(n, 10, 64)
			if e != nil || length < 0 {
				return errors.New("invalid Content-Length")
			}
		}
		retry, _ := strconv.Atoi(heads["retry-after"])
		if retry < 0 || retry > 86400 {
			retry = 0
		}
		return consume(ctx, code, length, heads["content-range"], heads["content-encoding"], time.Duration(retry)*time.Second, reader, f, out, h, pos, p, nil)
	}
	return errors.New("too many HTTP responses")
}
