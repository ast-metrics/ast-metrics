package rust

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRustMixedTestAndProduction(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         bool
	}{
		{"library", "pub mod price;\n#[cfg(test)] mod price_test;", false},
		{"after", "#[test] fn check() {}\npub fn price() {}", false},
		{"comment", "// #[test]\npub fn price() {}", false},
		{"literal", "const S: &str = \"#[cfg(test)]\";", false},
		{"test module", "use crate::price;\n#[cfg ( test )] mod checks {}", true},
		{"test function", "#[test]\n#[should_panic]\nfn check() {}", true},
		{"whole module", "#![cfg(test)]\nfn helper() {}", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lib.rs")
			if err := os.WriteFile(path, []byte(tc.source), 0644); err != nil {
				t.Fatal(err)
			}
			file, err := (RustRunner{}).Parse(path)
			if err != nil {
				t.Fatal(err)
			}
			if file.IsTest != tc.want {
				t.Fatalf("IsTest = %v, want %v", file.IsTest, tc.want)
			}
		})
	}
}
