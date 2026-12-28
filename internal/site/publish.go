package site

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"overgeared-codex/internal/companion"
)

//go:embed web
var web embed.FS

// marker is a file that every site has. A directory without it is not one that
// Write may replace.
const marker = "worker.js"

var validBase = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)*$`)

// CleanBase returns the path that a site is under as "/name", or "" for the
// root of a host.
func CleanBase(base string) (string, error) {
	base = strings.TrimSuffix("/"+strings.Trim(base, "/"), "/")
	if !validBase.MatchString(base) {
		return "", fmt.Errorf("%q is no path of a site", base)
	}
	return base, nil
}

// Program is the program for the browser, with what starts it.
type Program struct {
	Code, Starter []byte
}

// Compile builds the program for the browser. It needs the source of this
// module, in the working directory or above, and the go command.
func Compile(ctx context.Context) (Program, error) {
	dir, err := os.MkdirTemp("", "codex-wasm")
	if err != nil {
		return Program{}, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "codex.wasm")
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", out, "overgeared-codex/internal/site/wasm")
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if output, err := build.CombinedOutput(); err != nil {
		return Program{}, fmt.Errorf("build the program for the browser: %w\n%s", err, output)
	}
	var p Program
	if p.Code, err = os.ReadFile(out); err != nil {
		return Program{}, err
	}
	root, err := exec.CommandContext(ctx, "go", "env", "GOROOT").Output()
	if err != nil {
		return Program{}, fmt.Errorf("find the go installation: %w", err)
	}
	p.Starter, err = os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js"))
	return p, err
}

// indexFile is the name of the file with the Index.
const indexFile = "index.json.gz"

// Data returns the files with what the chapters up to upto say, by their
// names, or with all of it if upto is 0. They hold no sentences, and nothing that
// was decided about names from later chapters.
func Data(ctx context.Context, source companion.Source, upto int) (map[string][]byte, error) {
	all, err := source.Chapters(ctx)
	if err != nil {
		return nil, err
	}
	chapters := all
	if upto > 0 {
		chapters = slices.DeleteFunc(slices.Clone(all), func(n int) bool { return n > upto })
	}
	if len(chapters) == 0 {
		return nil, errors.New("there are no results to publish")
	}
	c, err := source.Read(ctx, slices.Max(all))
	if err != nil {
		return nil, err
	}
	index, files, err := Split(chapters, c)
	if err != nil {
		return nil, err
	}
	files[indexFile], err = pack(index)
	return files, err
}

// Read returns the library of a directory that holds the files of Data.
func Read(dir string) (*Library, error) {
	index, err := os.ReadFile(filepath.Join(dir, indexFile))
	if err != nil {
		return nil, err
	}
	l, err := Open(index)
	if err != nil {
		return nil, err
	}
	for _, p := range l.index.Parts {
		content, err := os.ReadFile(filepath.Join(dir, p.File))
		if err != nil {
			return nil, err
		}
		if err := l.Load(p.File, content); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// WriteData puts the files of Data into dir, in place of earlier ones.
func WriteData(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return replace(dir, files)
}

// replace writes the files into dir, and removes the compressed ones there
// that are not among them.
func replace(dir string, files map[string][]byte) error {
	old, err := filepath.Glob(filepath.Join(dir, "*.gz"))
	if err != nil {
		return err
	}
	for _, path := range old {
		if _, ok := files[filepath.Base(path)]; !ok {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Files returns the files of a site under base, by their paths.
func Files(ctx context.Context, source companion.Source, program Program, base string) (map[string][]byte, error) {
	data, err := Data(ctx, source, 0)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{"wasm_exec.js": program.Starter, ".nojekyll": {}}
	for name, content := range data {
		files["data/"+name] = content
	}
	if files["data/codex.wasm.gz"], err = compress(program.Code); err != nil {
		return nil, err
	}

	// The version tells browsers that a file differs from the one they keep.
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(h, "%s %d\n", name, len(files[name]))
		h.Write(files[name])
	}
	fill := map[string]string{"Base": base, "Version": hex.EncodeToString(h.Sum(nil))[:12], "Program": "codex.wasm.gz"}
	entries, err := fs.ReadDir(web, "web")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		t, err := template.ParseFS(web, "web/"+entry.Name())
		if err != nil {
			return nil, err
		}
		var b bytes.Buffer
		if err := t.Execute(&b, fill); err != nil {
			return nil, err
		}
		files[entry.Name()] = b.Bytes()
	}
	// A host answers with 404.html where it has no file, which is every page
	// until the worker is there.
	files["index.html"], files["404.html"] = files["start.html"], files["start.html"]
	delete(files, "start.html")
	return files, nil
}

// Write puts the files into dir. It removes the data of an earlier site there,
// and leaves everything else, such as the .git directory.
func Write(dir string, files map[string][]byte) error {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	visible := slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return !strings.HasPrefix(e.Name(), ".") })
	if _, err := os.Stat(filepath.Join(dir, marker)); visible && err != nil {
		return fmt.Errorf("%s holds something else than a site: give an empty directory", dir)
	}
	data := map[string][]byte{}
	for name, content := range files {
		if inside, ok := strings.CutPrefix(name, "data/"); ok {
			data[inside] = content
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return err
		}
	}
	return WriteData(filepath.Join(dir, "data"), data)
}
