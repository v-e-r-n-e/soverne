package main

import (
	"context"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type httpClient = http.Client

const buildDescription = "Built-in HTTPS, checkpoints, verification, backup, restore and paper search."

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

func pauseFor(retry string) time.Duration {
	if n, err := strconv.Atoi(retry); err == nil && n > 0 && n <= 86400 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(retry); err == nil && t.After(time.Now()) {
		return time.Until(t)
	}
	return 0
}

func stream(ctx context.Context, client *http.Client, target string, f File, out io.Writer, h hash.Hash, position int64, p *progress) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	if !permittedURL(req.URL, f.noHub) {
		return errors.New("only HTTPS publisher URLs are permitted")
	}
	if f.noHub {
		// A per-request copy leaves concurrent transfers on the same transport independent.
		restricted := *client
		priorCheck := restricted.CheckRedirect
		restricted.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if !permittedURL(req.URL, true) || len(via) >= 10 {
				return errors.New("redirect refused by --no-hf")
			}
			if priorCheck != nil {
				return priorCheck(req, via)
			}
			return nil
		}
		client = &restricted
	}
	req.Header.Set("User-Agent", "Soverne/"+version+" (https://so.verne.sh)")
	req.Header.Set("Accept-Encoding", "identity")
	if rangedTransfer(req.URL, f.Size, position) {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", position))
	}
	resp, err := client.Do(req)
	if err != nil {
		var e *url.Error
		if errors.As(err, &e) {
			// net/http includes the complete signed Location in parse errors.
			if strings.Contains(e.Err.Error(), "Location header") {
				return errors.New("invalid HTTPS redirect")
			}
			return fmt.Errorf("transfer failed (%w)", e.Err)
		}
		return err
	}
	defer resp.Body.Close()
	timeout := time.AfterFunc(2*time.Minute, cancel)
	defer timeout.Stop()
	return consume(ctx, resp.StatusCode, resp.ContentLength, resp.Header.Get("Content-Range"), resp.Header.Get("Content-Encoding"), pauseFor(resp.Header.Get("Retry-After")), resp.Body, f, out, h, position, p, timeout)
}
