package main

import (
	"net/http"
	"testing"
)

func TestPolicyMirrorResume(t *testing.T) {
	for _, mode := range []string{"prefer", "block", "partial"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			r, f, j := transferFixture(t)
			const publisher = "https://publisher.invalid/p"
			const mirror = "https://mirror.invalid/m"
			const blocked = "https://huggingface.co/blocked"
			f.URL = publisher
			f.Mirrors = []string{mirror}
			f.mirrorsFirst = true
			if mode == "block" {
				f.noHub = true
				f.Mirrors = []string{blocked, mirror}
			}
			client := makeClient()
			var calls int
			client.Transport = mock(func(req *http.Request) (*http.Response, error) {
				calls++
				switch calls {
				case 1:
					if req.URL.String() != mirror {
						t.Fatal("wrong first request", req.URL)
					}
					switch mode {
					case "partial":
						res := response(200, "abc")
						res.ContentLength = f.Size
						return res, nil
					case "block":
						res := response(302, "")
						res.Header.Set("Location", blocked)
						return res, nil
					}
					return response(404, ""), nil
				case 2:
					if req.URL.String() != publisher {
						t.Fatal("wrong fallback", req.URL)
					}
					if mode == "partial" {
						if req.Header.Get("Range") != "bytes=3-" {
							t.Fatal("lost verified progress between origins")
						}
						res := response(206, "defg")
						res.Header.Set("Content-Range", "bytes 3-6/7")
						return res, nil
					}
					return response(200, "abcdefg"), nil
				}
				t.Fatal("too many requests")
				return nil, nil
			})
			p := new(progress)
			_, err := receive(t.Context(), r, f, j, client, p)
			must(t, err)
			if calls != 2 || p.network.Load() != 7 {
				t.Fatal("wrong transfer budget")
			}
			must(t, checkLocal(t.Context(), r, f))
		})
	}
}
