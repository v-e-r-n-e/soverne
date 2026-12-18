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

func (s Selection) servingNotes() string {
	wanted := s.Systems
	if len(wanted) == 0 {
		wanted = targetNames
	}
	selected := map[string]bool{}
	for _, g := range s.Groups {
		selected[g.ID] = true
	}
	preserved := 0
	var gaps []string
	for _, g := range s.Groups {
		for _, model := range g.Serving {
			if !slices.ContainsFunc(g.Files, func(f File) bool { return f.Source == model.Source }) {
				continue
			}
			if model.Status == "archive" || !slices.ContainsFunc(model.Systems, func(os string) bool { return slices.Contains(wanted, os) }) {
				preserved++
				continue
			}
			for _, id := range model.Needs {
				if !selected[id] && !slices.Contains(gaps, id) {
					gaps = append(gaps, id)
				}
			}
		}
	}
	var out strings.Builder
	if preserved > 0 {
		fmt.Fprintf(&out, "  Models for preservation only on these systems: %d\n", preserved)
	}
	if len(gaps) > 0 {
		slices.Sort(gaps)
		fmt.Fprintf(&out, "  Missing companion collections: %s\n", strings.Join(gaps, ", "))
	}
	return out.String()
}
