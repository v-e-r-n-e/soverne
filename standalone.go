package main

import (
	"bufio"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed LICENSE
var license string

//go:embed THIRD_PARTY_NOTICES.txt
var notices string

// A plan contains only IDs from this catalog. An ordinary download with no
// plan can still be used by opening the program and choosing a preset.
func (c *Catalog) defaultSelection(exe string, interactive bool, input *bufio.Reader, out io.Writer) (Selection, error) {
	plan := filepath.Join(filepath.Dir(exe), "soverne-plan.json")
	s, err := c.readPlan(plan)
	if !os.IsNotExist(err) {
		return s, err
	}
	if !interactive {
		return Selection{}, errors.New("choose --profile trial, --only IDS or --plan FILE, or put soverne-plan.json beside the program")
	}
	fmt.Fprintln(out, "\nSoverne • Choose a library")
	for i, p := range []string{"trial", "large", "extra-large", "ultra"} {
		option, e := c.selectGroups(p, nil)
		if e != nil {
			return Selection{}, e
		}
		fmt.Fprintf(out, "  %d  %-12s  %s\n", i+1, p, human(option.Bytes))
	}
	fmt.Fprint(out, "\nEnter a number, or press Enter to cancel > ")
	choice, e := input.ReadString('\n')
	n := strings.TrimSpace(choice)
	if e != nil || n == "" {
		return Selection{}, errCancelled
	}
	switch n {
	case "1":
		n = "trial"
	case "2":
		n = "large"
	case "3":
		n = "extra-large"
	case "4":
		n = "ultra"
	}
	return c.selectGroups(n, nil)
}

var errCancelled = errors.New("cancelled")

func chooseFolder(home string, input *bufio.Reader, out io.Writer) (string, error) {
	fmt.Fprintf(out, "\nSoverne saves files in a Library folder.\nEnter an existing destination folder or press Enter for %s\n> ", home)
	raw, err := input.ReadString('\n')
	if err != nil {
		return "", errCancelled
	}
	dir := strings.TrimSpace(raw)
	if dir == "" {
		return home, nil
	}
	if len(dir) >= 2 && ((dir[0] == '"' && dir[len(dir)-1] == '"') || (dir[0] == '\'' && dir[len(dir)-1] == '\'')) {
		dir = dir[1 : len(dir)-1]
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("use the full path to an existing folder")
	}
	return dir, nil
}
