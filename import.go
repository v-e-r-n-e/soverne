package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type importSource struct {
	path string
	info os.FileInfo
}

// Compare filesystem identities rather than string prefixes. The input may
// sit beside Library on the destination drive, but never inside or above it.
func importFolders(src *os.Root, dst string) error {
	input, err := os.Lstat(src.Name())
	opened, statErr := src.Stat(".")
	if err != nil || statErr != nil || !input.IsDir() || !os.SameFile(input, opened) {
		return errors.New("import source changed or is a symlink")
	}
	output, err := os.Lstat(filepath.Join(dst, "Library"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if output != nil {
		if !output.IsDir() {
			return errors.New("Library must be a real directory")
		}
		if err := requireOutside(output, src.Name()); err != nil {
			return err
		}
	}
	return requireOutside(input, dst)
}

func importDigest(ctx context.Context, root *os.Root, f File) (string, error) {
	in, err := openLocal(root, f)
	if err != nil {
		return "", err
	}
	defer in.Close()
	return digest(ctx, in, f.Size)
}

// Match public names or content-addressed cache entries, then verify the
// actual SHA-256 before allowing a candidate near an existing .part file.
// A single candidate may satisfy several selected paths with the same bytes.
func matchImports(ctx context.Context, root *os.Root, sel Selection) ([]File, error) {
	byName := map[string][]int{}
	bySize := map[int64][]int{}
	for i, f := range sel.Files {
		add := func(name string) { byName[name] = append(byName[name], i) }
		add(path.Base(f.Path))
		if u, err := url.Parse(f.URL); err == nil && path.Base(u.Path) != path.Base(f.Path) {
			add(path.Base(u.Path))
		}
		if f.CID != "" {
			add(f.CID)
		}
		add(f.SHA)
		add("sha256-" + f.SHA)
		add("sha256:" + f.SHA)
		bySize[f.Size] = append(bySize[f.Size], i)
	}
	matched := make([]*importSource, len(sel.Files))
	var rejected int
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		// Ordinary Hub cache blobs are named by their Git object ID.
		// Only search by size in that case, then check SHA-256 as usual.
		base := d.Name()
		var gitBlob bool
		if len(base) == 40 && path.Base(path.Dir(name)) == "blobs" {
			_, e := hex.DecodeString(base)
			gitBlob = e == nil
		}
		ids := byName[base]
		if len(ids) == 0 && !gitBlob {
			return nil
		}
		info, err := root.Lstat(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if gitBlob {
			ids = bySize[info.Size()]
		}
		for _, i := range ids {
			if matched[i] != nil || sel.Files[i].Size != info.Size() {
				continue
			}
			candidate := &importSource{name, info}
			if info.Size() >= 250000000 {
				fmt.Printf("  Checking %s   %s\n", human(info.Size()), sel.Files[i].Path)
			}
			f := sel.Files[i]
			f.origin = candidate
			sum, err := importDigest(ctx, root, f)
			if err != nil {
				return err
			}
			ok := false
			for _, j := range ids {
				if sel.Files[j].Size == info.Size() && sel.Files[j].SHA == sum {
					if matched[j] == nil {
						matched[j] = candidate
					}
					ok = true
				}
			}
			if !ok {
				rejected++
			}
			break
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rejected != 0 {
		fmt.Printf("  Skipped %s with nonmatching SHA-256.\n", quantity(rejected, "candidate"))
	}
	var files []File
	for i, origin := range matched {
		if origin != nil {
			f := sel.Files[i]
			f.origin = origin
			files = append(files, f)
		}
	}
	return files, nil
}

func importCommand(ctx context.Context, c *Catalog, sel Selection, src, dst string, input *bufio.Reader, yes bool) error {
	if src == "" {
		return errors.New("import needs --from PATH to an existing local folder")
	}
	src, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	info, err := os.Lstat(src)
	if err != nil || !info.IsDir() {
		return errors.New("choose a real import directory, without a symlink")
	}
	checkDrives, err := watchFolders(src, dst)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = importFolders(root, dst); err != nil {
		return err
	}
	fmt.Printf("Offline import   %s selected\n  From   %s\n  To     %s\n", quantity(len(sel.Files), "file"), src, filepath.Join(dst, "Library"))
	files, err := matchImports(ctx, root, sel)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("no selected files matched by name, size and SHA-256. No files written")
	}
	need, free, err := preflight(dst, Selection{Files: files})
	if err != nil {
		return err
	}
	fmt.Printf("  Verified %d of %d selected files in the source. %s to copy • %s free\n", len(files), len(sel.Files), human(need), human(free))
	if free < need+reserve {
		return errors.New("not enough space to import the matched files")
	}
	if !yes {
		fmt.Print("Only verified matches and recovery metadata will be copied. The source stays unchanged.\nType IMPORT to proceed > ")
		a, err := input.ReadString('\n')
		if err != nil || strings.TrimSpace(a) != "IMPORT" {
			fmt.Println("Cancelled. No files written.")
			return nil
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = checkDrives(); err != nil {
		return err
	}
	if err = importFolders(root, dst); err != nil {
		return err
	}
	job, err := beginCopy(ctx, c, root, dst, sel, files)
	if err != nil {
		return err
	}
	for _, f := range files {
		job.jobs <- f
	}
	if err = job.finish(); err != nil {
		return fmt.Errorf("verified %d of %d selected files in this import: %w", job.copied.Load(), len(sel.Files), err)
	}
	if len(files) < len(sel.Files) {
		fmt.Println("The source covered part of the selection. Import another folder or use fetch for any remaining files.")
	}
	return status(ctx, dst, sel)
}
