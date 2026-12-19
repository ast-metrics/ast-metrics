// Package repo reads a git repository: its working tree, or any revision
// laid out in a private tree that the user's checkout never sees.
package repo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

// Repo is a git repository, or a plain directory when Git is false.
type Repo struct {
	Root   string
	Git    bool
	common string
	// TestHelpers adds test-to-test edges for impact analysis only.
	TestHelpers bool
}

// Open finds the repository a path belongs to.
func Open(path string) (*Repo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, err
	}
	top, err := run(abs, []string{"LC_ALL=C"}, "rev-parse", "--show-toplevel")
	if err != nil {
		// The repository is there, git refuses to read it: common in a
		// container, and not the same as having none.
		if strings.Contains(err.Error(), "dubious ownership") {
			return nil, err
		}
		return &Repo{Root: abs}, nil
	}
	r := &Repo{Root: strings.TrimSpace(top), Git: true}
	common, err := run(r.Root, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	r.common = filepath.Join(strings.TrimSpace(common), "ast-metrics-architecture")
	return r, nil
}

func run(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// Git runs a git command at the root of the repository.
func (r *Repo) Git_(args ...string) (string, error) { return run(r.Root, nil, args...) }

// Resolve turns a ref into a commit sha.
func (r *Repo) Resolve(ref string) (string, error) {
	out, err := run(r.Root, nil, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("unknown revision %q", ref)
	}
	return strings.TrimSpace(out), nil
}

// DefaultBranch names the branch pull requests land on.
func (r *Repo) DefaultBranch() string {
	if out, err := run(r.Root, nil, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		return strings.TrimSpace(out)
	}
	for _, name := range []string{"origin/main", "origin/master", "main", "master"} {
		if _, err := r.Resolve(name); err == nil {
			return name
		}
	}
	return "HEAD"
}

// MergeBase is where two revisions parted.
func (r *Repo) MergeBase(a, b string) (string, error) {
	out, err := run(r.Root, nil, "merge-base", a, b)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (r *Repo) cacheDir() string {
	if !r.Git || os.Getenv("AST_METRICS_ARCHITECTURE_CACHE") == "off" {
		return ""
	}
	return filepath.Join(r.common, "parsed")
}

// Tree parses the working tree as it is, uncommitted changes included.
func (r *Repo) Tree() (*codegraph.Graph, error) {
	var files []string
	if r.Git {
		out, err := run(r.Root, nil, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(out, "\x00") {
			if p == "" {
				continue
			}
			if _, err := os.Lstat(filepath.Join(r.Root, p)); err == nil {
				files = append(files, p)
			}
		}
	} else {
		filepath.WalkDir(r.Root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p == r.Root {
					return nil
				}
				if name := d.Name(); name != "." && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor") {
					return filepath.SkipDir
				}
				return nil
			}
			if rel, err := filepath.Rel(r.Root, p); err == nil {
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
	}
	return codegraph.Parse(r.Root, files, codegraph.Options{TestHelpers: r.TestHelpers, CacheDir: r.cacheDir()})
}

// At parses a revision. The files are laid out in a tree of their own under
// the git directory, with an index of its own: moving from one revision to
// the next writes only what differs, and the checkout is never touched.
// slot names the tree, so that two revisions can be held side by side.
func (r *Repo) At(sha, slot string) (*codegraph.Graph, error) {
	if !r.Git {
		return nil, fmt.Errorf("%s is not a git repository", r.Root)
	}
	// A commit never changes: what one build of the engine read from it is
	// kept. Another build may read it differently, and the difference would
	// pass for a change of the project.
	kept := ""
	if build := codegraph.BuildID(); r.cacheDir() != "" && build != "" {
		version := graphVersion
		if r.TestHelpers {
			version += "-tests"
		}
		kept = filepath.Join(r.common, "graphs", build, version+"-"+sha+".json")
		if data, err := os.ReadFile(kept); err == nil {
			graph := &codegraph.Graph{}
			if json.Unmarshal(data, graph) == nil {
				graph.Parsed = 0
				return graph, nil
			}
		}
	}
	tree, release, err := r.hold(slot)
	if err != nil {
		return nil, err
	}
	defer release()
	files, blobs, err := r.layout(sha, tree)
	if err != nil {
		return nil, err
	}
	graph, err := codegraph.Parse(tree, files, codegraph.Options{TestHelpers: r.TestHelpers, CacheDir: r.cacheDir(), Contents: blobs})
	if err == nil && kept != "" {
		if data, err := json.Marshal(graph); err == nil && os.MkdirAll(filepath.Dir(kept), 0o755) == nil {
			replace(kept, data)
		}
	}
	return graph, err
}

// abandoned is how long a claim on a tree is believed. Reading a revision
// takes seconds: past this, whoever held it was killed.
const abandoned = 30 * time.Minute

// hold claims the tree of a slot until release is called. Two readers of one
// tree would each rewrite it under the other, and the wrong graph would be
// kept for good under the name of a commit. When another call or another
// process has the tree, this one reads from a tree of its own rather than
// wait for it.
func (r *Repo) hold(slot string) (string, func(), error) {
	tree := filepath.Join(r.common, "src-"+slot)
	if err := os.MkdirAll(r.common, 0o755); err != nil {
		return "", nil, err
	}
	claim := tree + ".lock"
	err := os.Mkdir(claim, 0o755)
	if info, statErr := os.Stat(claim); err != nil && statErr == nil && time.Since(info.ModTime()) > abandoned {
		_ = os.Remove(claim)
		err = os.Mkdir(claim, 0o755)
	}
	if err == nil {
		return tree, func() { _ = os.Remove(claim) }, nil
	}
	private, err := os.MkdirTemp(r.common, "src-"+slot+"-")
	if err != nil {
		return "", nil, err
	}
	return private, func() {
		_ = os.RemoveAll(private)
		_ = os.Remove(private + ".json")
	}, nil
}

// replace writes a file in one step, so that no reader sees half of it. A
// failed write is a graph computed again next time.
func replace(name string, data []byte) {
	f, err := os.CreateTemp(filepath.Dir(name), ".tmp-")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if f.Close() == nil && err == nil {
		_ = os.Rename(f.Name(), name)
	}
}

// layout writes, under dir, the files of a revision that reading it takes:
// sources and manifests, not the assets and data that make most of the
// weight of a repository. It remembers which blob each file holds, so that
// moving from one revision to another writes only what differs. It returns
// every path of the revision, and the blob of each file it wrote.
func (r *Repo) layout(sha, dir string) ([]string, map[string]string, error) {
	out, err := run(r.Root, nil, "ls-tree", "-r", "-z", sha)
	if err != nil {
		return nil, nil, err
	}
	wanted := map[string]string{}
	var all []string
	for _, entry := range strings.Split(out, "\x00") {
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		// Links and submodules are not files to read.
		if !ok || len(fields) != 3 || fields[1] != "blob" || fields[0] == "120000" {
			continue
		}
		all = append(all, name)
		if codegraph.Needed(name) {
			wanted[name] = fields[2]
		}
	}
	state := dir + ".json"
	held := map[string]string{}
	if data, err := os.ReadFile(state); err == nil {
		_ = json.Unmarshal(data, &held)
	}
	if _, err := os.Stat(dir); err != nil {
		held = map[string]string{}
	}
	// The state is dropped while the tree changes: an interrupted run
	// starts again from nothing rather than from a tree it cannot trust.
	_ = os.Remove(state)
	for name := range held {
		if wanted[name] == "" {
			_ = os.Remove(filepath.Join(dir, filepath.FromSlash(name)))
		}
	}
	var missing []string
	for name, blob := range wanted {
		if held[name] != blob {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		var ask bytes.Buffer
		for _, name := range missing {
			ask.WriteString(wanted[name] + "\n")
		}
		cmd := exec.Command("git", "cat-file", "--batch")
		cmd.Dir, cmd.Stdin = r.Root, &ask
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return nil, nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		reader := bufio.NewReaderSize(pipe, 1<<20)
		made := map[string]bool{}
		for _, name := range missing {
			header, err := reader.ReadString('\n')
			if err != nil {
				return nil, nil, fmt.Errorf("git cat-file: %w", err)
			}
			var blob, kind string
			var size int
			if _, err := fmt.Sscanf(header, "%s %s %d", &blob, &kind, &size); err != nil {
				return nil, nil, fmt.Errorf("git cat-file: unexpected %q", strings.TrimSpace(header))
			}
			content := make([]byte, size+1)
			if _, err := io.ReadFull(reader, content); err != nil {
				return nil, nil, fmt.Errorf("git cat-file: %w", err)
			}
			target := filepath.Join(dir, filepath.FromSlash(name))
			if parent := filepath.Dir(target); !made[parent] {
				if err := os.MkdirAll(parent, 0o755); err != nil {
					return nil, nil, err
				}
				made[parent] = true
			}
			if err := os.WriteFile(target, content[:size], 0o644); err != nil {
				return nil, nil, err
			}
		}
		if err := cmd.Wait(); err != nil {
			return nil, nil, err
		}
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	if data, err := json.Marshal(wanted); err == nil {
		_ = os.WriteFile(state, data, 0o644)
	}
	return all, wanted, nil
}

// Layout lays the sources of a revision out in the tree a slot names, and
// returns where.
func (r *Repo) Layout(sha, slot string) (string, error) {
	if !r.Git {
		return "", fmt.Errorf("%s is not a git repository", r.Root)
	}
	dir := filepath.Join(r.common, "src-"+slot)
	_, _, err := r.layout(sha, dir)
	return dir, err
}

// graphVersion changes when what is read from a commit does.
const graphVersion = "5"

// Purge removes everything that is kept beside the repository's own data.
func (r *Repo) Purge() error {
	if !r.Git {
		return nil
	}
	return os.RemoveAll(r.common)
}

// Scratch names a file kept beside the repository's own data, out of the
// working tree; empty outside a git repository.
func (r *Repo) Scratch(name string) string {
	if !r.Git {
		return ""
	}
	if err := os.MkdirAll(r.common, 0o755); err != nil {
		return ""
	}
	return filepath.Join(r.common, name)
}
