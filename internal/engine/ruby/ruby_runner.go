package ruby

import (
	"os"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	engine "github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/file"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/pterm/pterm"
)

// Language is the value written on pb.File.ProgrammingLanguage.
const Language = "Ruby"

// RubyRunner parses Ruby 3.4 and newer with Prism, the parser those Rubies
// ship. Prism runs through the ruby executable on PATH, so the syntax that is
// understood is the syntax of that Ruby.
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
}

func (r *RubyRunner) Ensure() error {
	// Ruby is checked per file. Failing Ensure would abort every language.
	return nil
}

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
	parsed, err := parsePrism(path)
	if err != nil {
		// A missing Ruby is a property of the machine, not of this file. Keep
		// the file so the failure is visible, and let the other languages run.
		return &pb.File{
			Path:                path,
			ProgrammingLanguage: Language,
			Stmts:               engine.FactoryStmts(),
			Errors:              []string{err.Error()},
		}, nil
	}
	return buildFile(path, src, parsed.Tree, parsed.Errors), nil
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
