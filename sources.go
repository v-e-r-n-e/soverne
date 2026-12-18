package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
)

// These records refer only to peer metadata matched during catalog review.
// Neither a plan nor a magnet can add download URLs to the HTTP client.
type Torrent struct {
	Provider string `json:"provider"`
	V1       string `json:"v1"`
	V2       string `json:"v2"`
	Name     string `json:"name"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	URL      string `json:"url"`
}

// Keep trackers, web seeds and third-party URL lookups out of exported links.
// The user chooses whether to give these identities to a BitTorrent client.
func (t Torrent) magnet() string {
	id := "magnet:?xt=urn:btih:" + t.V1
	if t.V2 != "" {
		id += "&xt=urn:btmh:1220" + t.V2
	}
	return id + "&dn=" + url.QueryEscape(t.Name)
}

// Some small ModelScope Git blobs respond to Range with a 200 containing
// only the suffix. Request a full response and verify its saved prefix.
func rangedTransfer(u *url.URL, size, position int64) bool {
	return position > 0 && !(strings.EqualFold(u.Hostname(), "modelscope.cn") && size <= 8<<20)
}

func hubHost(host string) bool {
	host = strings.TrimRight(strings.ToLower(host), ".")
	for _, domain := range []string{"huggingface.co", "huggingface.com", "hf.co", "huggingfaceusercontent.com", "hf.space", "hf-mirror.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func permittedURL(u *url.URL, noHub bool) bool {
	if u == nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.Contains(u.Host, "\\") {
		return false
	}
	if !noHub {
		return true
	}
	// Use one canonical host interpretation for requests and redirects.
	for _, ch := range u.Hostname() {
		if !(ch == '.' || ch == '-' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9') {
			return false
		}
	}
	return !hubHost(u.Hostname())
}

func (f File) endpoints() []string {
	list := make([]string, 0, len(f.Mirrors)+1)
	appendTarget := func(raw string) {
		if f.noHub {
			u, err := url.Parse(raw)
			if err != nil || !permittedURL(u, true) {
				return
			}
		}
		list = append(list, raw)
	}
	if !f.mirrorsFirst {
		appendTarget(f.URL)
	}
	for _, m := range f.Mirrors {
		appendTarget(m)
	}
	if f.mirrorsFirst {
		appendTarget(f.URL)
	}
	return list
}

func (s Selection) sourcePolicy(noHub, mirrorsFirst bool) (int, int64) {
	var missing int
	var n int64
	for i := range s.Files {
		f := &s.Files[i]
		f.noHub, f.mirrorsFirst = noHub, mirrorsFirst
		if noHub && f.Size > 0 && len(f.endpoints()) == 0 {
			missing++
			n += f.Size
		}
	}
	return missing, n
}

// listGaps is a metadata lookup. It does not claim that a listed file is
// absent from a local disk or that a peer will be online.
func (s Selection) listGaps(dst io.Writer) error {
	out := bufio.NewWriter(dst)
	for _, file := range s.Files {
		file.noHub = true
		if file.Size > 0 && len(file.endpoints()) == 0 {
			fmt.Fprintf(out, "%s  %d  %s\n", file.SHA, file.Size, file.Path)
		}
	}
	return out.Flush()
}

func (s Selection) showSources(dst io.Writer, magnets bool) error {
	out := bufio.NewWriter(dst)
	seen := map[string]bool{}
	for _, g := range s.Groups {
		if !magnets {
			fmt.Fprintln(out, g.ID, "·", g.Title)
		}
		for i, source := range g.Sources {
			var n, mirrors int
			var cids []string
			var size int64
			hosts := map[string]int{}
			for _, f := range g.Files {
				if f.Source != i {
					continue
				}
				n++
				if f.CID != "" {
					cids = append(cids, fmt.Sprintf("    %s  ipfs://%s", f.Path, f.CID))
				}
				size += f.Size
				if len(f.Mirrors) > 0 {
					mirrors++
				}
				for _, raw := range append([]string{f.URL}, f.Mirrors...) {
					if u, e := url.Parse(raw); e == nil {
						hosts[u.Hostname()]++
					}
				}
			}
			if n == 0 {
				continue
			}
			if !magnets {
				fmt.Fprintf(out, "  %s   %s   %d/%d files with HTTPS mirrors\n    %s\n", source.Name, human(size), mirrors, n, source.URL)
				if source.Version != "" {
					fmt.Fprintln(out, "    Revision", source.Version)
				}
				if source.Rights != "" {
					fmt.Fprintln(out, "    Terms", source.Rights)
				}
				for _, row := range cids {
					fmt.Fprintln(out, row)
				}
				names := make([]string, 0, len(hosts))
				for host := range hosts {
					names = append(names, host)
				}
				sort.Strings(names)
				for _, h := range names {
					fmt.Fprintf(out, "    %s   %d\n", h, hosts[h])
				}
			}
			for _, t := range source.Torrents {
				if magnets {
					if !seen[t.V1] {
						fmt.Fprintln(out, t.magnet())
					}
				} else {
					fmt.Fprintf(out, "    %s torrent   %s total · %d files · %s\n", t.Provider, human(t.Bytes), t.Files, t.V1)
				}
				seen[t.V1] = true
			}
		}
	}
	if magnets && len(seen) == 0 {
		return errors.New("no matched torrents in this selection")
	}
	if !magnets && len(seen) > 0 {
		fmt.Fprintln(out, "\nUse sources --magnets with the same selection to export links. A torrent may include extra files. Peer clients can upload data and expose your IP address.")
	}
	return out.Flush()
}

func (c *Catalog) browse(dst io.Writer, query []string, setup bool) error {
	out := bufio.NewWriter(dst)
	matches := 0
	for _, g := range c.Groups {
		if setup && len(g.Serving) == 0 {
			continue
		}
		var search strings.Builder
		fmt.Fprintf(&search, "%s %s %s %s %s", g.ID, g.Section, g.Title, g.Note, g.Use)
		for _, sc := range g.Sources {
			fmt.Fprint(&search, " ", sc.Name)
		}
		for _, m := range g.Serving {
			fmt.Fprint(&search, " ", m.Engine, " ", m.Hardware, " ", m.Note, " ", m.Setup)
			fmt.Fprint(&search, " ", strings.Join(m.Systems, " "), " ", strings.Join(m.companions(targetNames), " "))
		}
		for _, f := range g.Files {
			fmt.Fprint(&search, " ", f.Path, " ", strings.Join(f.Tags, " "))
		}
		haystack := strings.ToLower(search.String())
		ok := true
		for _, q := range query {
			if !strings.Contains(haystack, strings.ToLower(q)) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		matches++
		fmt.Fprintf(out, "%-20s %12s  %s\n", g.ID, human(g.Bytes), g.Title)
		if !setup && len(query) == 0 {
			continue
		}
		if len(g.Serving) == 0 {
			fmt.Fprintf(out, "  %s\n", g.Note)
		}
		for _, m := range g.Serving {
			src := g.Sources[m.Source]
			var n int64
			for _, f := range g.Files {
				if f.Source == m.Source {
					n += f.Size
				}
			}
			fmt.Fprintf(out, "  %s · %s · %s\n  %s\n", src.Name, human(n), m.Engine, m.Hardware)
			if setup {
				fmt.Fprintln(out, " ", m.Note)
				if len(m.Systems) != 0 {
					fmt.Fprintln(out, "  Systems", strings.Join(m.Systems, ", "))
				}
				if len(m.Needs) != 0 {
					fmt.Fprintln(out, "  Keep", strings.Join(m.Needs, ", "))
				}
				for _, system := range targetNames {
					if extra := m.BySystem[system]; len(extra) != 0 {
						fmt.Fprintf(out, "  Keep for %s   %s\n", system, strings.Join(extra, ", "))
					}
				}
				fmt.Fprintln(out, " ", m.Setup)
				if strings.Contains(m.Command, "$LIB") {
					fmt.Fprintln(out, "  Use a Unix shell. Set LIB to your absolute Library path.")
				}
				if strings.Contains(m.Command, "$ENV") {
					fmt.Fprintln(out, "  Set ENV to the prepared Python environment.")
				}
				switch m.Status {
				case "external":
					fmt.Fprintln(out, "  Stage the separate container before going offline.")
				case "trial", "tested":
					fmt.Fprintln(out, "  Offline CPU check on Linux x64.")
				case "reviewed":
					fmt.Fprintln(out, "  Reviewed setup. Test with the network disconnected.")
				}
				if m.Command != "" {
					fmt.Fprintln(out, m.Command)
				}
				fmt.Fprintln(out, src.URL)
				for _, ref := range m.References {
					fmt.Fprintln(out, ref)
				}
				fmt.Fprintln(out)
			}
		}
	}
	if matches == 0 {
		return errors.New("no matching collection in this edition")
	}
	return out.Flush()
}
