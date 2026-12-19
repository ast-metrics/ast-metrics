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
		{"async runtime", "#[tokio::test(flavor = \"multi_thread\")]\nasync fn check() {}", true},
		{"not test", "#[cfg(not(test))]\nfn price() {}", false},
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

func TestRustIntegrationTestsDirectory(t *testing.T) {
	root := t.TempDir()
	write := func(name, source string) string {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("shop/Cargo.toml", "[package]\nname = \"shop\"\n")
	for name, want := range map[string]bool{
		"shop/tests/api.rs": true, "shop/tests/common/mod.rs": true,
		"shop/src/tests/price.rs": false, "elsewhere/tests/price.rs": false,
	} {
		file, err := (RustRunner{}).Parse(write(name, "fn fixture() {}"))
		if err != nil {
			t.Fatal(err)
		}
		if file.IsTest != want {
			t.Errorf("%s: IsTest = %v", name, file.IsTest)
		}
	}
}
