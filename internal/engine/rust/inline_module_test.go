package rust

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
)

// parseRustDeps parses a source and names what it depends on.
func parseRustDeps(t *testing.T, src string) []string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lib.rs")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := RustRunner{}
	file, err := runner.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, dep := range engine.DependenciesAtEveryScope(file) {
		name := dep.Namespace
		if dep.ClassName != "" {
			name += "::" + dep.ClassName
		}
		names = append(names, name)
	}
	return names
}

func TestAPathInsideAnInlineModuleReadsFromTheFileModule(t *testing.T) {
	tests := []struct {
		inline []string
		path   string
		want   string
	}{
		{inline: nil, path: "super::Timestamp", want: "super::Timestamp"},
		{inline: []string{"tests"}, path: "super::Timestamp", want: "self::Timestamp"},
		{inline: []string{"tests"}, path: "self::helper", want: "self::tests::helper"},
		{inline: []string{"tests"}, path: "super::super::Store", want: "super::Store"},
		{inline: []string{"a", "b"}, path: "super::Item", want: "self::a::Item"},
		{inline: []string{"a"}, path: "super::super::super::Top", want: "super::super::Top"},
		{inline: []string{"tests"}, path: "crate::model::User", want: "crate::model::User"},
		{inline: []string{"tests"}, path: "serde::Serialize", want: "serde::Serialize"},
	}
	for _, test := range tests {
		if got := fromFileModule(test.inline, test.path); got != test.want {
			t.Errorf("fromFileModule(%v, %q) = %q, want %q", test.inline, test.path, got, test.want)
		}
	}
}

func TestAPathWrittenWhereItIsUsedIsADependency(t *testing.T) {
	src := "struct End {\n    stats: crate::stats::Stats,\n}\nfn f() { let x = super::util::helper::<u8>(); let v = Vec::new(); }\n"
	got := map[string]bool{}
	for _, dep := range parseRustDeps(t, src) {
		got[dep] = true
	}
	for _, want := range []string{"crate::stats::Stats", "super::util::helper"} {
		if !got[want] {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if got["Vec::new"] || got["Vec"] {
		t.Errorf("a path that starts nowhere in the crate was read: %v", got)
	}
}
