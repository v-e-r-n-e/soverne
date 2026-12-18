//go:build compact

package main

import (
	"bytes"
	"crypto/sha256"
	"io"
	"strings"
	"testing"
)

func TestCompactResponse(t *testing.T) {
	for _, tc := range []struct {
		reply string
		ok    bool
	}{
		{"HTTP/2 302 Found\r\nLocation: https://example.test/dl\r\n\r\nHTTP/2 206\r\ncontent-range: bytes 3-5/6\r\nContent-Length: 3\r\n\r\ndef", true},
		{"HTTP/1.1 200 OK\r\n\r\nabcdef", true},
		{"HTTP/1.1 100 Continue\r\n\r\nHTTP/2 200\r\n\r\nabcdef", true},
		{"HTTP/1.1 200 OK\r\n\r\nwrong!", false},
		{"HTTP/2 200\r\ncontent-length: 6\r\ncontent-length: 6\r\n\r\nabcdef", false},
		{"HTTP/2 503\r\nRetry-After: 20\r\n\r\n", false},
		{"HTTP/2 206\r\ncontent-range: bytes 3-5/6\r\n\r\ndefghi", false},
		{"HTTP/2 206\r\ncontent-range: bytes 0-5/6\r\n\r\nabcdef", false},
		{"HTTP/2 403\r\n\r\n", false},
	} {
		var out bytes.Buffer
		h := sha256.New()
		io.WriteString(h, "abc")
		err := curlBody(t.Context(), strings.NewReader(tc.reply), File{Size: 6}, &out, h, 3, new(progress))
		if tc.ok != (err == nil) || tc.ok && out.String() != "def" {
			t.Fatalf("reply %q, err %v", tc.reply, err)
		}
	}
}
