package conformance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"google.golang.org/protobuf/proto"
)

// Keep the language and filename together. Several engines use the filename
// to resolve namespaces or decide whether a file contains tests.
var parserInputs = []struct{ lang, filename, broken string }{
	{langGo, "sample.go", "package p\nfunc f( {\n"},
	{langPHP, "sample.php", "<?php class Broken { function f( {"},
	{langPython, "sample.py", "def f(:\n    pass\n"},
	{langTS, "sample.ts", "export function f( {"},
	{langJava, "Sample.java", "class Sample { void f( {"},
	{langCSharp, "Sample.cs", "class Sample { void f( {"},
	{langRust, "sample.rs", "pub fn f( {"},
	{langCpp, "sample.cpp", "int f( {"},
	{langRuby, "sample.rb", "def f(\n"},
	{langRattle, "sample.rt", "pub fn f( {"},
}

// FuzzParserRecovery checks the public runner, including postprocessing and
// metrics. A syntax error is allowed. A panic or inconsistent recovery is not.
func FuzzParserRecovery(f *testing.F) {
	for i, tc := range parserInputs {
		f.Add(uint8(i), []byte(tc.broken))
		f.Add(uint8(i), []byte{})
		for _, sc := range scenarios {
			if src, ok := sc.impl[tc.lang]; ok && (sc.name == "if_else" || sc.name == "baseline") {
				f.Add(uint8(i), []byte(src))
			}
		}
	}
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, selector uint8, source []byte) {
		if len(source) > 8192 {
			t.Skip()
		}
		tc := parserInputs[int(selector)%len(parserInputs)]
		path := filepath.Join(dir, tc.filename)
		if err := os.WriteFile(path, source, 0600); err != nil {
			t.Fatal(err)
		}
		run := func() *pb.File {
			r := runnerFor(tc.lang)
			r.SetConfiguration(configuration.NewConfiguration())
			file, err := r.Parse(path)
			if err != nil {
				t.Fatalf("%s: %v", tc.lang, err)
			}
			if file == nil || file.Stmts == nil {
				t.Fatalf("%s: no file tree", tc.lang)
			}
			analyzer.AnalyzeFile(file)
			return file
		}
		if !proto.Equal(run(), run()) {
			t.Fatalf("%s: repeated analysis produced different results", tc.lang)
		}
	})
}
