// Sovereign is a local downloader for an immutable catalog.
// A plan selects IDs only. It never supplies a URL, path, command or script.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

//go:embed catalog.json.gz
var packed []byte

const version = "1.0.0"

type Source struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Rights  string `json:"rights"`
	Version string `json:"version"`
}
type File struct {
	Path    string   `json:"path"`
	Size    int64    `json:"size"`
	SHA     string   `json:"sha256"`
	URL     string   `json:"url"`
	Mirrors []string `json:"mirrors,omitempty"`
	Source  int      `json:"source"`
	Name    string   `json:"name,omitempty"`
}
type Group struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Note    string   `json:"note"`
	Use     string   `json:"use"`
	Tier    int      `json:"tier"`
	Section string   `json:"section"`
	Bytes   int64    `json:"bytes"`
	Trial   bool     `json:"trial"`
	Files   []File   `json:"files"`
	Sources []Source `json:"sources"`
}
type Catalog struct {
	Edition string  `json:"edition"`
	Groups  []Group `json:"groups"`
	Hash    string  `json:"-"`
}
type Plan struct {
	Format  int      `json:"format"`
	Catalog string   `json:"catalog"`
	Groups  []string `json:"groups"`
}

func hexsum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func loadCatalog() (*Catalog, error) {
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	defer z.Close()
	b, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	c := Catalog{Hash: hexsum(b)}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	ids, paths := map[string]bool{}, map[string]bool{}
	for _, g := range c.Groups {
		if ids[g.ID] || g.ID == "" || len(g.Files) == 0 {
			return nil, errors.New("invalid collection")
		}
		ids[g.ID] = true
		var total int64
		for _, f := range g.Files {
			p := strings.ToLower(f.Path)
			_, err := hex.DecodeString(f.SHA)
			if paths[p] || !fs.ValidPath(f.Path) || !filepath.IsLocal(filepath.FromSlash(f.Path)) || !strings.HasPrefix(f.Path, g.ID+"/") || strings.Contains(f.Path, `\`) || f.Size < 0 || len(f.SHA) != 64 || err != nil || f.Source < 0 || f.Source >= len(g.Sources) {
				return nil, fmt.Errorf("catalog error in %q", f.Path)
			}
			for _, u := range append([]string{f.URL}, f.Mirrors...) {
				if !strings.HasPrefix(u, "https://") {
					return nil, fmt.Errorf("non-HTTPS source for %q", f.Path)
				}
			}
			paths[p] = true
			total += f.Size
		}
		if total != g.Bytes {
			return nil, fmt.Errorf("size mismatch in %s", g.ID)
		}
	}
	return &c, nil
}

type Selection struct {
	Groups []Group
	Files  []File
	Bytes  int64
}

func (c *Catalog) selectGroups(profile string, ids []string) (Selection, error) {
	var s Selection
	want := map[string]bool{}
	for _, id := range ids {
		if want[id] || id == "" {
			return s, errors.New("duplicate or empty collection ID")
		}
		want[id] = true
	}
	profile = strings.ReplaceAll(strings.ToLower(profile), " ", "-")
	t, ok := map[string]int{"": 0, "trial": 0, "large": 1, "extra-large": 2, "ultra": 3}[profile]
	if !ok {
		return s, fmt.Errorf("unknown profile %q", profile)
	}
	for _, g := range c.Groups {
		if want[g.ID] || g.Tier <= t || (profile == "trial" && g.Trial) {
			delete(want, g.ID)
			s.Groups = append(s.Groups, g)
			s.Files = append(s.Files, g.Files...)
			s.Bytes += g.Bytes
		}
	}
	if len(want) > 0 || len(s.Files) == 0 {
		return s, errors.New("plan includes unknown collections or is empty")
	}
	return s, nil
}
func (c *Catalog) readPlan(path string) (Selection, error) {
	var p Plan
	f, err := os.Open(path)
	if err != nil {
		return Selection{}, err
	}
	defer f.Close()
	if x, err := f.Stat(); err != nil || !x.Mode().IsRegular() || x.Size() > 1<<17 {
		return Selection{}, errors.New("plan must be a small JSON file")
	}
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err = d.Decode(&p); err != nil {
		return Selection{}, err
	}
	if d.Decode(&struct{}{}) != io.EOF || p.Format != 1 || p.Catalog != c.Hash {
		return Selection{}, errors.New("plan and catalog differ. Use the builder and plan from the same ZIP")
	}
	return c.selectGroups("", p.Groups)
}
func human(n int64) string {
	for _, unit := range []struct {
		scale int64
		label string
	}{{1e12, "TB"}, {1e9, "GB"}, {1e6, "MB"}, {1e3, "kB"}} {
		if n >= unit.scale {
			return fmt.Sprintf("%.2f %s", float64(n)/float64(unit.scale), unit.label)
		}
	}
	return fmt.Sprintf("%d B", n)
}
func help() {
	fmt.Print(`Sovereign • personal offline library
  sovereign                      Preview the plan next to the program and confirm
  sovereign plan                 Show sizes and free space without changes
  sovereign fetch                Resume or start, with confirmation
  sovereign verify               Read and SHA-256 check every selected file offline
  sovereign list                 Show available collection IDs and sizes
  sovereign papers "solar cells" Find titles in the local index or sample
  sovereign text 0707.3139       Extract one paper to the Exports folder
  sovereign pdf 0707.3139        Extract the latest locally held PDF
  sovereign version              Print program and catalog versions

Options follow the command and come before any search words
  --dir PATH        Existing folder on your drive. Defaults to the program folder.
                    The program stores downloads in its Library subfolder.
  --profile NAME    trial, large, extra-large or ultra
  --only IDS        Comma-separated collection IDs instead of a plan
  --plan FILE       Explicit plan path instead of sovereign-plan.json
  --jobs N          Simultaneous transfers, 1 to 6. Default 2.
  --yes             Skip the typed prompt for fetch
  --abstract        Search abstracts as well as titles for papers
  --limit N         Results to show, 1 to 200. Default 20.

Keep the program, plan and Library folder together. Stop with Ctrl+C.
Rerun the same command to resume. Verify after copying to a second drive.
No downloaded software is installed or executed.
`)
}

func main() {
	interactive := len(os.Args) == 1
	reader := bufio.NewReader(os.Stdin)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], reader)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "\nSovereign:", err)
	}
	if interactive && runtime.GOOS == "windows" {
		fmt.Print("Press Enter to close. ")
		reader.ReadString('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string, input *bufio.Reader) error {
	cmd := "fetch"
	if len(args) != 0 {
		cmd = args[0]
		args = args[1:]
	}
	switch cmd {
	case "-h", "--help", "help":
		help()
		return nil
	case "version", "list", "fetch", "plan", "verify", "papers", "text", "pdf":
	default:
		return fmt.Errorf("unknown command %q. Run sovereign help", cmd)
	}
	c, err := loadCatalog()
	if err != nil {
		return err
	}
	if cmd == "version" {
		fmt.Printf("Sovereign %s • edition %s • %s/%s\nCatalog SHA-256 %s\n", version, c.Edition, runtime.GOOS, runtime.GOARCH, c.Hash)
		return nil
	}
	if cmd == "list" {
		for _, g := range c.Groups {
			fmt.Printf("%-20s %12s  %s\n", g.ID, human(g.Bytes), g.Title)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home := filepath.Dir(exe)
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dest := flags.String("dir", home, "existing destination folder")
	plan := flags.String("plan", "", "path to plan")
	profile := flags.String("profile", "", "selection preset")
	only := flags.String("only", "", "collection IDs")
	jobs := flags.Int("jobs", 2, "concurrent transfers")
	yes := flags.Bool("yes", false, "accept transfers")
	abstract := flags.Bool("abstract", false, "search abstracts")
	limit := flags.Int("limit", 20, "number of papers")
	flags.Usage = help
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *jobs < 1 || *jobs > 6 || *limit < 1 || *limit > 200 {
		return errors.New("use 1–6 jobs and 1–200 search results")
	}
	if *dest == "" {
		return errors.New("choose an existing destination folder")
	}
	dir, err := filepath.Abs(*dest)
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("destination must already exist. Check the mount at %s", dir)
	}
	if cmd == "papers" || cmd == "text" || cmd == "pdf" {
		if *profile != "" || *only != "" || *plan != "" || *yes {
			return errors.New("paper commands read the local library directly")
		}
		return paperCommand(ctx, c, dir, cmd, strings.TrimSpace(strings.Join(flags.Args(), " ")), *abstract, *limit)
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected argument. Run sovereign help")
	}
	if *profile != "" && *only != "" || *plan != "" && (*profile != "" || *only != "") {
		return errors.New("choose one of --profile, --only or --plan")
	}
	var sel Selection
	switch {
	case *profile != "":
		sel, err = c.selectGroups(*profile, nil)
	case *only != "":
		sel, err = c.selectGroups("", strings.Split(*only, ","))
	default:
		if *plan == "" {
			*plan = filepath.Join(home, "sovereign-plan.json")
		}
		sel, err = c.readPlan(*plan)
		if os.IsNotExist(err) {
			return errors.New("no sovereign-plan.json next to the program. Extract the whole ZIP or run sovereign plan --profile trial")
		}
	}
	if err != nil {
		return err
	}
	fmt.Printf("\nSOVEREIGN   /   %s\n\n", c.Edition)
	if len(sel.Groups) <= 10 || cmd == "plan" {
		for _, g := range sel.Groups {
			fmt.Printf("  %12s  %s\n", human(g.Bytes), g.Title)
		}
	} else {
		summary := map[string]int64{}
		var keys []string
		for _, g := range sel.Groups {
			if _, ok := summary[g.Section]; !ok {
				keys = append(keys, g.Section)
			}
			summary[g.Section] += g.Bytes
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("  %12s  %s\n", human(summary[k]), k)
		}
	}
	fmt.Printf("\n  %d collections   %d files   %s (%d bytes)\n  Destination   %s\n", len(sel.Groups), len(sel.Files), human(sel.Bytes), sel.Bytes, filepath.Join(dir, "Library"))
	if cmd == "verify" {
		return verifyLocal(ctx, dir, sel)
	}
	needed, free, err := preflight(dir, sel)
	if err != nil {
		return err
	}
	fmt.Printf("  Remaining     %s minimum\n  Free space    %s\n\n", human(needed), human(free))
	if free < needed+reserve {
		return fmt.Errorf("leave at least %s free after transfer. Choose fewer collections or a different drive", human(reserve))
	}
	if cmd == "plan" {
		fmt.Println("No files written. Use fetch to begin.")
		return nil
	}
	fmt.Println("Transfers go to publishers and their mirrors. Review their terms before use.\nNo software will run automatically. Press Ctrl+C to pause and rerun to resume.")
	if !*yes {
		fmt.Print("\nType DOWNLOAD to start, or Enter to cancel > ")
		a, err := input.ReadString('\n')
		if err != nil || strings.TrimSpace(a) != "DOWNLOAD" {
			fmt.Println("Cancelled. No files written.")
			return nil
		}
	}
	return fetch(ctx, c, dir, sel, *jobs)
}
