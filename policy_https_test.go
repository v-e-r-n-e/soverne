package main

import (
	"bytes"
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"
)

func TestPolicyGoRedirects(t *testing.T) {
	client := makeClient()
	const origin = "https://mirror.invalid/start"
	for _, tc := range []struct {
		noHF     bool
		location string
		allow    bool
	}{
		{true, "//cas-bridge.XETHUB.hF.Co.:443/public?token=do-not-log", false},
		{true, "https://cdn-lfs.huggingface.co/weights", false},
		{true, "http://mirror.invalid/insecure", false},
		{true, "https://user@mirror.invalid/dl", false},
		{true, "https://mirror.invalid/%?token=do-not-log", false},
		{true, "../download", true},
		{true, "https://archive.invalid/dl", true},
		{false, "https://cdn-lfs.huggingface.co/weights", true},
	} {
		var calls int
		client.Transport = mock(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				res := response(302, "redirect body")
				res.Header.Set("Location", tc.location)
				return res, nil
			}
			if !tc.allow || calls > 2 {
				t.Fatalf("contacted disallowed destination %s", r.URL.Host)
			}
			if r.Referer() != "" {
				t.Fatal("lost standard redirect policy")
			}
			return response(200, "ok"), nil
		})
		var out bytes.Buffer
		f := File{Size: 2, noHub: tc.noHF}
		err := stream(t.Context(), client, origin, f, &out, sha256.New(), 0, new(progress))
		if tc.allow {
			must(t, err)
			if calls != 2 || out.String() != "ok" {
				t.Fatal("allowed redirect failed")
			}
		} else if err == nil || calls != 1 || out.Len() > 0 || strings.Contains(err.Error(), "do-not-log") {
			t.Fatalf("redirect was accepted or disclosed, calls=%d err=%v", calls, err)
		}
	}
}
