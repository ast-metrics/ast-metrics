package rattle

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/rust/module"
	Treesitter "github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	"github.com/ast-metrics/ast-metrics/internal/file"
	pb "github.com/ast-metrics/ast-metrics/pb"

	"github.com/pterm/pterm"
)

type RattleRunner struct {
	progressbar   *pterm.SpinnerPrinter
	Configuration *configuration.Configuration
	foundFiles    file.FileList
	// crates locates the files in the module tree of their crate. Files are
	// parsed in parallel, and the cache is shared by every one of them.
	crates *module.Cache
}

func (r RattleRunner) Name() string                            { return "Rattle" }
func (r RattleRunner) IsRequired() bool                        { return len(r.getFileList().Files) > 0 }
func (r *RattleRunner) Ensure() error                          { return nil }
func (r *RattleRunner) SetProgressbar(p *pterm.SpinnerPrinter) { r.progressbar = p }
func (r *RattleRunner) SetConfiguration(c *configuration.Configuration) {
	r.Configuration = c
	// the files found were those of the previous configuration
	r.foundFiles = file.FileList{}
}

func (r RattleRunner) DumpAST() []*pb.File {
	// One cache for the whole run: every file of a crate otherwise reads the
	// same Cargo.toml again.
	r.crates = module.NewCache()
	return engine.DumpFiles(
		r.getFileList().Files,
		r.progressbar,
		func(path string) (*pb.File, error) { return r.Parse(path) },
		engine.DumpOptions{Label: r.Name()},
	)
}

func (r RattleRunner) Finish() error {
	if r.progressbar != nil {
		r.progressbar.Stop()
	}
	return nil
}

func (r RattleRunner) Parse(path string) (*pb.File, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return &pb.File{Path: path, ProgrammingLanguage: "Rattle"}, err
	}

	file, err := Treesitter.CachedVisit(r.Configuration, r.Name(), path, src, NewTreeSitterAdapter(src))
	if err != nil {
		return file, err
	}
	r.nameTheModuleAfterItsPath(file, path)

	// The filename is local to this checkout and is not part of the parsed tree.
	file.IsTest = file.IsTest || strings.HasSuffix(path, "_test.rt") || r.isIntegrationTest(path)

	return file, nil
}

// isIntegrationTest tells a file of the tests directory beside a Cargo.toml.
// Cargo compiles it for tests only, its fixtures and helpers included.
func (r RattleRunner) isIntegrationTest(path string) bool {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for dir := filepath.Dir(absolute); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if filepath.Base(dir) == "tests" && r.crates.NameOf(filepath.Dir(dir)) != "" {
			return true
		}
	}
	return false
}

// nameTheModuleAfterItsPath spells the namespace of a parsed file the way a
// use statement spells it from outside, "demo::artifact" where the file is
// src/artifact/mod.rs of the crate demo, and anchors the use paths of the file
// the same way: `use crate::clearing::Clearing` depends on demo::clearing, and
// `use super::shared` on the module beside the importing one. A file outside
// of any crate keeps its bare name, which is all it has.
func (r RattleRunner) nameTheModuleAfterItsPath(file *pb.File, path string) {
	location, found := r.crates.Locate(path)
	if !found {
		return
	}
	engine.RenameNamespace(file, location.Path())
	// A dependency may be listed at more than one scope, and is anchored once.
	anchored := make(map[*pb.StmtExternalDependency]bool)
	for _, dependency := range engine.DependenciesAtEveryScope(file) {
		if dependency != nil && dependency.Namespace != "" && !anchored[dependency] {
			anchored[dependency] = true
			dependency.Namespace = module.Anchor(location, dependency.Namespace)
		}
	}
}

func (r *RattleRunner) getFileList() file.FileList {
	if r.foundFiles.Files != nil {
		return r.foundFiles
	}
	finder := file.Finder{Configuration: *r.Configuration}
	if r.Configuration.FileDiscovery != nil {
		if fd, ok := r.Configuration.FileDiscovery.(*file.FileDiscovery); ok {
			finder.Discovery = fd
		}
	}
	extensions := r.Configuration.GetExtensionsForLanguage("rattle")
	var lists []file.FileList
	for _, ext := range extensions {
		lists = append(lists, finder.Search(ext))
	}
	r.foundFiles = file.MergeFileLists(lists...)
	return r.foundFiles
}
