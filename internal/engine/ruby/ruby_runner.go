package ruby

import (
	"os"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	Treesitter "github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	"github.com/ast-metrics/ast-metrics/internal/file"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/pterm/pterm"
)

const Language = "Ruby"

type RubyRunner struct {
	progressbar   *pterm.SpinnerPrinter
	Configuration *configuration.Configuration
	foundFiles    file.FileList
}

func (r RubyRunner) Name() string { return Language }

func (r RubyRunner) IsRequired() bool {
	return len(r.getFileList().Files) > 0
}

func (r *RubyRunner) SetProgressbar(progressbar *pterm.SpinnerPrinter) {
	r.progressbar = progressbar
}

func (r *RubyRunner) SetConfiguration(configuration *configuration.Configuration) {
	r.Configuration = configuration
	// the files found were those of the previous configuration
	r.foundFiles = file.FileList{}
}

func (r *RubyRunner) Ensure() error { return nil }

func (r RubyRunner) Finish() error {
	if r.progressbar != nil {
		r.progressbar.Stop()
	}
	return nil
}

func (r RubyRunner) DumpAST() []*pb.File {
	return engine.DumpFiles(
		r.getFileList().Files,
		r.progressbar,
		func(path string) (*pb.File, error) { return r.Parse(path) },
		engine.DumpOptions{Label: r.Name()},
	)
}

func (r RubyRunner) Parse(path string) (*pb.File, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return &pb.File{Path: path, ProgrammingLanguage: Language}, err
	}

	return Treesitter.CachedFile(r.Configuration, r.Name(), path, "", src, func() (*pb.File, error) {
		return r.parseBytes(path, src)
	})
}

func (r RubyRunner) parseBytes(path string, src []byte) (*pb.File, error) {
	adapter := NewTreeSitterAdapter(src)
	parsed, err := Treesitter.Parse(adapter, src)
	if err != nil {
		return &pb.File{Path: path, ProgrammingLanguage: Language}, err
	}
	defer parsed.Close()
	root := parsed.Root

	v := Treesitter.NewVisitor(adapter, path, src)
	v.Visit(root)
	file := v.Result()
	file.ProgrammingLanguage = Language
	file.IsTest = isTestPath(path)
	clearEmptyFileNamespace(file)
	promoteModules(file, adapter, root)
	if root != nil && root.HasError() {
		file.Errors = append(file.Errors, "Parse error")
	}
	return file, nil
}

func isTestPath(path string) bool {
	base := strings.ToLower(path)
	return strings.HasSuffix(base, "_test.rb") || strings.HasSuffix(base, "_spec.rb")
}

func (r *RubyRunner) getFileList() file.FileList {
	if r.foundFiles.Files != nil {
		return r.foundFiles
	}
	if r.Configuration == nil {
		r.foundFiles = file.FileList{Files: []string{}}
		return r.foundFiles
	}
	finder := file.Finder{Configuration: *r.Configuration}
	if r.Configuration.FileDiscovery != nil {
		if discovery, ok := r.Configuration.FileDiscovery.(*file.FileDiscovery); ok {
			finder.Discovery = discovery
		}
	}
	var lists []file.FileList
	for _, ext := range r.Configuration.GetExtensionsForLanguage("ruby") {
		lists = append(lists, finder.Search(ext))
	}
	r.foundFiles = file.MergeFileLists(lists...)
	if r.foundFiles.Files == nil {
		r.foundFiles.Files = []string{}
	}
	return r.foundFiles
}
