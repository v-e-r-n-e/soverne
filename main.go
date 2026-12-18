// Soverne is a local downloader for an immutable catalog.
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

const version = "1.2.0"

type Source struct {
	Torrents []Torrent `json:"torrents,omitempty"`
	Name     string    `json:"name"`
	URL      string    `json:"url"`
	Rights   string    `json:"rights"`
	Version  string    `json:"version"`
}
type File struct {
	origin              *importSource
	CID                 string `json:"cid,omitempty"`
	noHub, mirrorsFirst bool
	Path                string   `json:"path"`
	Size                int64    `json:"size"`
	SHA                 string   `json:"sha256"`
	URL                 string   `json:"url"`
	Mirrors             []string `json:"mirrors,omitempty"`
	Source              int      `json:"source"`
	Name                string   `json:"name,omitempty"`
	Tags                []string `json:"tags"`
	Locks               []string `json:"locks,omitempty"`
}
type HardwareProfile struct {
	Device  string   `json:"device"`
	Memory  int      `json:"memory"`
	Count   int      `json:"count"`
	Host    int      `json:"host,omitempty"`
	Systems []string `json:"systems"`
}
type Serving struct {
	BySystem   map[string][]string `json:"bySystem,omitempty"`
	Setup      string              `json:"setup"`
	Command    string              `json:"command,omitempty"`
	References []string            `json:"references,omitempty"`
	Profiles   []HardwareProfile   `json:"profiles"`
	Systems    []string            `json:"systems"`
	Source     int                 `json:"source"`
	Engine     string              `json:"engine"`
	Hardware   string              `json:"hardware"`
	Status     string              `json:"status"`
	Note       string              `json:"note"`
	Needs      []string            `json:"needs"`
}
type Group struct {
	Serving []Serving `json:"serving,omitempty"`
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Note    string    `json:"note"`
	Use     string    `json:"use"`
	Tier    int       `json:"tier"`
	Section string    `json:"section"`
	Bytes   int64     `json:"bytes"`
	Trial   bool      `json:"trial"`
	Files   []File    `json:"files"`
	Sources []Source  `json:"sources"`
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
	Systems []string `json:"systems,omitempty"`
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
	Systems []string
	Groups  []Group
	Files   []File
	Bytes   int64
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
	// Reject ambiguous duplicate keys, case variants and a null systems list.
	// Omitting systems is how an all-platform plan requests the entire catalog.
	d := json.NewDecoder(io.LimitReader(f, (1<<17)+1))
	token, e := d.Token()
	if e != nil || token != json.Delim('{') {
		return Selection{}, errors.New("expected a plan object")
	}
	fields := map[string]any{"format": &p.Format, "catalog": &p.Catalog, "groups": &p.Groups, "systems": &p.Systems}
	for d.More() {
		k, e := d.Token()
		key, ok := k.(string)
		if e != nil || !ok || fields[key] == nil {
			return Selection{}, errors.New("unknown or repeated plan field")
		}
		if err := d.Decode(fields[key]); err != nil {
			return Selection{}, err
		}
		if key == "systems" && len(p.Systems) == 0 {
			return Selection{}, errors.New("select at least one target operating system")
		}
		delete(fields, key)
	}
	token, e = d.Token()
	if e != nil || token != json.Delim('}') || d.Decode(&struct{}{}) != io.EOF || p.Format != 1 || p.Catalog != c.Hash {
		return Selection{}, errors.New("plan and catalog differ. Use a program and plan from the same edition")
	}
	s, err := c.selectGroups("", p.Groups)
	if err != nil {
		return s, err
	}
	return s.forSystems(p.Systems)
}
func quantity[T int | int64](n T, singular string) string {
	if n != 1 {
		singular += "s"
	}
	return fmt.Sprintf("%d %s", n, singular)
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
	fmt.Print(`Soverne • personal offline library
  soverne                      Choose a destination, preview the plan and confirm
  soverne plan                 Show sizes and free space without changes
  soverne fetch                Resume or start, with confirmation
  soverne status               Show saved progress without using the network
  soverne verify               Read and SHA-256 check every selected file offline
  soverne backup --to PATH     Copy the selection to another folder offline
  soverne import --from PATH   Verify and copy matches from a local folder offline
  soverne restore --from PATH  Recover a selection from a backup offline
  soverne list                 Show available collection IDs and sizes
  soverne catalog [words]      Search the embedded catalog without a network
  soverne setup [words]        Read local setup instructions for a model
  soverne sources              Show the origins and torrents in the plan
  soverne papers "solar cells" Find titles in the local index or sample
  soverne text 0707.3139       Extract one paper to the Exports folder
  soverne pdf 0707.3139        Extract the latest locally held PDF
  soverne licenses             Read program and dependency notices offline
  soverne version              Print program and catalog versions

Options follow the command and come before any search words
  --dir PATH        Existing folder on your drive. Defaults to the program folder.
                    The program stores downloads in its Library subfolder.
  --profile NAME    trial, large, extra-large or ultra
  --only IDS        Comma-separated collection IDs instead of a plan
  --plan FILE       Choose a saved plan instead of soverne-plan.json
  --os SYSTEMS      Target files for linux,macos,windows,android (all by default).
                    Use with --profile or --only. A plan saves its target systems.
  --backup PATH     Check both drives with plan. Write a second copy during fetch.
  --magnets         Print matching magnet links only (sources). No peer traffic.
  --prefer-mirrors  Try catalog mirrors first, then the original URL (plan/fetch)
  --no-hf           Skip Hub URLs + redirects in fetch/plan. List gaps in sources
  --jobs N          Simultaneous transfers, 1 to 6. Default 2.
  --yes             Skip the transfer confirmation
  --abstract        Search abstracts as well as titles for papers
  --limit N         Results to show, 1 to 200. Default 20.

Keep the matching program and plan together. Stop with Ctrl+C.
Rerun the same command to resume. Verify after copying to a second drive.
No downloaded software is installed or executed.
`)
	fmt.Println(buildDescription)
}

func main() {
	interactive := len(os.Args) == 1
	reader := bufio.NewReader(os.Stdin)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], reader)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "\nSoverne:", err)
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
	interactive := len(args) == 0
	cmd := "fetch"
	if len(args) != 0 {
		cmd = args[0]
		args = args[1:]
	}
	switch cmd {
	case "licenses":
		fmt.Print(license, "\n", notices)
		return nil
	case "-h", "--help", "help":
		help()
		return nil
	case "version", "list", "catalog", "setup", "sources", "fetch", "plan", "verify", "status", "backup", "restore", "import", "papers", "text", "pdf":
	default:
		return fmt.Errorf("unknown command %q. Run soverne help", cmd)
	}
	c, err := loadCatalog()
	if err != nil {
		return err
	}
	if cmd == "version" {
		fmt.Printf("Soverne %s • edition %s • %s/%s\nCatalog SHA-256 %s\n", version, c.Edition, runtime.GOOS, runtime.GOARCH, c.Hash)
		fmt.Println(buildDescription)
		return nil
	}
	if cmd == "list" || cmd == "catalog" || cmd == "setup" {
		for _, q := range args {
			if strings.HasPrefix(q, "-") {
				return errors.New("use catalog or setup with optional search words")
			}
		}
		return c.browse(os.Stdout, args, cmd == "setup")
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
	systems := flags.String("os", "", "target operating systems")
	to := flags.String("to", "", "backup destination")
	from := flags.String("from", "", "backup to restore or folder to import")
	backup := flags.String("backup", "", "second copy during fetch")
	jobs := flags.Int("jobs", 2, "concurrent transfers")
	yes := flags.Bool("yes", false, "accept transfers")
	abstract := flags.Bool("abstract", false, "search abstracts")
	limit := flags.Int("limit", 20, "number of papers")
	magnets := flags.Bool("magnets", false, "print matching magnet URIs")
	noHub := flags.Bool("no-hf", false, "avoid Hugging Face hosts")
	mirrorsFirst := flags.Bool("prefer-mirrors", false, "try reviewed HTTPS mirrors first")
	flags.Usage = help
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *magnets && cmd != "sources" {
		return errors.New("use --magnets with sources")
	}
	if *noHub && *magnets {
		return errors.New("choose --no-hf to list gaps or --magnets to export torrent identities")
	}
	if (*noHub && cmd != "sources" || *mirrorsFirst) && cmd != "fetch" && cmd != "plan" {
		return errors.New("use --no-hf with sources, plan or fetch. Use --prefer-mirrors with plan or fetch")
	}
	if *jobs < 1 || *jobs > 6 || *limit < 1 || *limit > 200 {
		return errors.New("use 1–6 jobs and 1–200 search results")
	}
	if *backup != "" && cmd != "fetch" && cmd != "plan" || *to != "" && cmd != "backup" || *from != "" && cmd != "restore" && cmd != "import" {
		return errors.New("use --backup with plan or fetch, --to with backup and --from with restore or import")
	}
	if *systems != "" && *only == "" && *profile == "" {
		return errors.New("use --os only with a profile or --only. Saved plans already contain their targets")
	}
	var sel Selection
	if interactive {
		sel, err = c.defaultSelection(exe, true, input, os.Stdout)
		if err == nil {
			fmt.Printf("\nSelected %s • %s\n", quantity(len(sel.Groups), "collection"), human(sel.Bytes))
			*dest, err = chooseFolder(home, input, os.Stdout)
		}
		if errors.Is(err, errCancelled) {
			fmt.Println("Cancelled. No files written.")
			return nil
		}
		if err != nil {
			return err
		}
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
		return errors.New("unexpected argument. Run soverne help")
	}
	if *profile != "" && *only != "" || *plan != "" && (*profile != "" || *only != "") {
		return errors.New("choose one of --profile, --only or --plan")
	}
	switch {
	case interactive:
		// Selected above so the user can choose a drive of the right size.
	case *profile != "":
		sel, err = c.selectGroups(*profile, nil)
	case *only != "":
		sel, err = c.selectGroups("", strings.Split(*only, ","))
	case *plan != "":
		sel, err = c.readPlan(*plan)
	default:
		sel, err = c.defaultSelection(exe, false, input, os.Stdout)
	}
	if err != nil {
		return err
	}
	if *systems != "" {
		sel, err = sel.forSystems(strings.Split(*systems, ","))
		if err != nil {
			return err
		}
	}
	if cmd == "sources" {
		if *noHub {
			return sel.listGaps(os.Stdout)
		}
		return sel.showSources(os.Stdout, *magnets)
	}
	fmt.Printf("\nSOVERNE   /   %s\n\n", c.Edition)
	if len(sel.Systems) > 0 {
		fmt.Println("  Saved for", strings.Join(sel.Systems, ", "))
	}
	if cmd == "import" {
		return importCommand(ctx, c, sel, *from, dir, input, *yes)
	}
	if cmd == "restore" || cmd == "backup" {
		src, dst := dir, *to
		if cmd == "restore" {
			src, dst = *from, dir
		}
		return localCommand(ctx, c, sel, src, dst, cmd, input, *yes)
	}
	if cmd == "status" {
		return status(ctx, dir, sel)
	}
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
	fmt.Printf("\n  %s   %s   %s (%s)\n  Destination   %s\n", quantity(len(sel.Groups), "collection"), quantity(len(sel.Files), "file"), human(sel.Bytes), quantity(sel.Bytes, "byte"), filepath.Join(dir, "Library"))
	if cmd == "verify" {
		return verifyLocal(ctx, dir, sel)
	}
	if notes := sel.servingNotes(); notes != "" {
		fmt.Print(notes)
	}
	missing, missingBytes := sel.sourcePolicy(*noHub, *mirrorsFirst)
	if *noHub {
		fmt.Println("  Hugging Face hosts disabled, including redirects.")
		if missing > 0 {
			fmt.Printf("  %s (%s) have no alternate HTTPS route. Use sources --no-hf to list them.\n", quantity(missing, "file"), human(missingBytes))
		}
	} else if *mirrorsFirst {
		fmt.Println("  Trying HTTPS mirrors before the publisher.")
	}
	checkDrives, err := watchFolders(dir, *backup)
	if err != nil {
		return err
	}
	needed, free, err := preflight(dir, sel)
	if err != nil {
		return err
	}
	fmt.Printf("  Disk needed   %s estimated\n  Free space    %s\n\n", human(needed), human(free))
	if free < needed+reserve {
		return fmt.Errorf("need %s more free space including a %s reserve. Choose fewer collections or a different drive", human(needed+reserve-free), human(reserve))
	}
	if *backup != "" {
		if err := copyPreflight(dir, *backup, sel, needed); err != nil {
			return err
		}
	}
	if cmd == "plan" {
		fmt.Println("No files written. Use fetch to begin.")
		return nil
	}
	fmt.Println("Transfers use HTTPS from publishers and catalog mirrors. Review terms with sources first.\nNo software will run automatically. Press Ctrl+C to pause and rerun to resume.")
	if !*yes {
		fmt.Print("\nType DOWNLOAD to start, or Enter to cancel > ")
		a, err := input.ReadString('\n')
		if err != nil || strings.TrimSpace(a) != "DOWNLOAD" {
			fmt.Println("Cancelled. No files written.")
			return nil
		}
	}
	if err := checkDrives(); err != nil {
		return err
	}
	return fetch(ctx, c, dir, sel, *jobs, *backup)
}
