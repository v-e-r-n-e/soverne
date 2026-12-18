package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var targetNames = []string{"linux", "macos", "windows", "android"}

func (s Selection) forSystems(targets []string) (Selection, error) {
	if targets == nil {
		return s, nil
	}
	var filtered Selection
	if len(targets) == 0 {
		return filtered, errors.New("select at least one target operating system")
	}
	for _, name := range targets {
		if !slices.Contains(targetNames, name) || slices.Contains(filtered.Systems, name) {
			return Selection{}, fmt.Errorf("unknown or repeated target operating system %q", name)
		}
		filtered.Systems = append(filtered.Systems, name)
	}
	for _, g := range s.Groups {
		var files []File
		g.Bytes = 0
		for _, f := range g.Files {
			if !slices.ContainsFunc(f.Tags, func(t string) bool {
				os, ok := strings.CutPrefix(t, "os:")
				return ok && (os == "all" || slices.Contains(targets, os))
			}) {
				continue
			}
			// A shared wheel may survive a platform filter under several locks.
			// Retain only complete environments for the selected platforms.
			var locks []string
			for _, lock := range f.Locks {
				parts := strings.Split(lock, "-")
				if len(parts) == 3 && slices.Contains(targets, parts[1]) {
					locks = append(locks, lock)
				}
			}
			f.Locks = locks
			files = append(files, f)
			g.Bytes += f.Size
		}
		if len(files) == 0 {
			continue
		}
		g.Files = files
		filtered.Groups = append(filtered.Groups, g)
		filtered.Bytes += g.Bytes
		filtered.Files = append(filtered.Files, files...)
	}
	if len(filtered.Files) == 0 {
		return Selection{}, errors.New("no files for the selected systems")
	}
	return filtered, nil
}

func (s Selection) plan(c *Catalog) Plan {
	p := Plan{Format: 1, Catalog: c.Hash, Systems: s.Systems}
	for _, g := range s.Groups {
		p.Groups = append(p.Groups, g.ID)
	}
	return p
}

func (m Serving) companions(wanted []string) []string {
	out := append([]string(nil), m.Needs...)
	for _, system := range wanted {
		for _, id := range m.BySystem[system] {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

func (s Selection) servingNotes() string {
	wanted := s.Systems
	if len(wanted) == 0 {
		wanted = targetNames
	}
	selected := map[string]bool{}
	for _, g := range s.Groups {
		selected[g.ID] = true
	}
	var other, extra []string
	var gaps []string
	for _, g := range s.Groups {
		for _, model := range g.Serving {
			if !slices.ContainsFunc(g.Files, func(f File) bool { return f.Source == model.Source }) {
				continue
			}
			if !slices.ContainsFunc(model.Systems, func(os string) bool { return slices.Contains(wanted, os) }) {
				other = append(other, g.Sources[model.Source].Name+" ("+strings.Join(model.Systems, "/")+")")
				continue
			}
			if model.Status == "external" {
				extra = append(extra, g.Sources[model.Source].Name)
			}
			for _, id := range model.companions(wanted) {
				if !selected[id] && !slices.Contains(gaps, id) {
					gaps = append(gaps, id)
				}
			}
		}
	}
	var out strings.Builder
	if len(other) > 0 {
		fmt.Fprintf(&out, "  Other systems needed for %s. See 'soverne setup' for compatible machines.\n", quantity(len(other), "model"))
	}
	if len(extra) > 0 {
		fmt.Fprintf(&out, "  Extra software to save before disconnecting: %s. See 'soverne setup'.\n", strings.Join(extra, ", "))
	}
	if len(gaps) > 0 {
		slices.Sort(gaps)
		fmt.Fprintf(&out, "  Missing companion collections: %s\n", strings.Join(gaps, ", "))
	}
	return out.String()
}
