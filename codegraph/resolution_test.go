package codegraph

import (
	"reflect"
	"testing"
)

// Every case below was found by comparing the graph with what a reference
// tool reads of a real project: the TypeScript compiler on nest, nikic's
// parser on Symfony. See internal/architecture/audit.

func imports(t *testing.T, files map[string]string) *Graph {
	t.Helper()
	root := t.TempDir()
	graph, err := Parse(root, write(t, root, files), Options{})
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func expect(t *testing.T, graph *Graph, want map[string][]string) {
	t.Helper()
	for from, targets := range want {
		if got := graph.Imports[from]; !reflect.DeepEqual(got, targets) {
			t.Errorf("%s imports %v, want %v", from, got, targets)
		}
	}
}

func TestTypeScriptResolvesAPackageOfTheWorkspace(t *testing.T) {
	graph := imports(t, map[string]string{
		// the manifest at the top carries the name of one of its packages
		"package.json":                 `{"name": "@acme/core"}`,
		"packages/core/package.json":   `{"name": "@acme/core", "exports": {".": "./index.js", "./internal": "./internal.js"}}`,
		"packages/core/index.ts":       "export const core = 1;\n",
		"packages/core/internal.ts":    "export const inner = 1;\n",
		"packages/ui/package.json":     `{"name": "@acme/ui", "main": "dist/index.js"}`,
		"packages/ui/src/index.ts":     "export const ui = 1;\n",
		"packages/app/package.json":    `{"name": "@acme/app"}`,
		"packages/app/main.ts":         "import { core } from '@acme/core';\nimport { inner } from '@acme/core/internal';\nimport { ui } from '@acme/ui';\nimport React from 'react';\nexport const all = [core, inner, ui, React];\n",
		"packages/app/node_modules.ts": "export {};\n",
	})
	expect(t, graph, map[string][]string{
		"packages/app/main.ts": {"packages/core/index.ts", "packages/core/internal.ts", "packages/ui/src/index.ts"},
	})
	if libs := graph.Libraries["packages/app/main.ts"]; !reflect.DeepEqual(libs, []string{"react"}) {
		t.Errorf("react alone is a library of main.ts, got %v", libs)
	}
}

func TestTypeScriptResolvesTheAliasesOfTheCompiler(t *testing.T) {
	graph := imports(t, map[string]string{
		"package.json":       `{"name": "site"}`,
		"tsconfig.json":      "{\n  // comments and trailing commas are allowed here\n  \"extends\": \"./tsconfig.base.json\",\n}\n",
		"tsconfig.base.json": `{"compilerOptions": {"baseUrl": ".", "paths": {"@/*": ["./src/*"], "config": ["./src/settings.ts"]}}}`,
		"src/lib/format.ts":  "export function format() { return 1 }\n",
		"src/settings.ts":    "export const settings = 1;\n",
		"src/pages/home.ts":  "import { format } from '@/lib/format';\nimport { settings } from 'config';\nimport { other } from 'src/lib/format';\nexport const home = [format, settings, other];\n",
	})
	expect(t, graph, map[string][]string{
		"src/pages/home.ts": {"src/lib/format.ts", "src/settings.ts"},
	})
}

func TestTypeScriptFollowsANameThroughABarrel(t *testing.T) {
	graph := imports(t, map[string]string{
		"package.json":           `{"name": "shop"}`,
		"src/index.ts":           "export * from './models/index.js';\n",
		"src/models/index.ts":    "export { Order } from './order.js';\nexport * from './user.js';\n",
		"src/models/order.ts":    "export class Order {}\n",
		"src/models/user.ts":     "export class User {}\n",
		"src/cart.ts":            "import { Order, User } from './index.js';\nexport function cart(o: Order, u: User) { return [o, u] }\n",
		"test/fixtures/order.ts": "export class Order {}\nexport class Unrelated {}\n",
		// a name that only a file nothing imports declares must stay there
		"src/report.ts": "import { Unrelated } from 'some-library';\nexport const r = new Unrelated();\n",
	})
	expect(t, graph, map[string][]string{
		"src/cart.ts":   {"src/index.ts", "src/models/order.ts", "src/models/user.ts"},
		"src/report.ts": nil,
	})
}

func TestTypeScriptReadsTheIndexOfThePackageFromBelow(t *testing.T) {
	graph := imports(t, map[string]string{
		"package.json":           `{"name": "lib"}`,
		"index.ts":               "export interface Filter {}\n",
		"decorators/index.ts":    "export const nothing = 1;\n",
		"decorators/core/use.ts": "import { Filter } from '../../index.js';\nexport class Use { constructor(public f: Filter) {} }\n",
	})
	expect(t, graph, map[string][]string{"decorators/core/use.ts": {"index.ts"}})
}

func TestTypeScriptTellsAModuleOfNodeFromADirectoryOfItsName(t *testing.T) {
	graph := imports(t, map[string]string{
		"package.json":    `{"name": "lib", "dependencies": {"multer": "1"}}`,
		"repl/index.ts":   "export const local = 1;\n",
		"multer/index.ts": "export const upload = 1;\n",
		"start.ts":        "import type { ReplOptions } from 'repl';\nimport multer from 'multer';\nexport const s: ReplOptions[] = [multer];\n",
		"shell.ts":        "import { local } from './repl/index.js';\nimport { upload } from './multer/index.js';\nexport const sh = [local, upload];\n",
	})
	expect(t, graph, map[string][]string{
		"start.ts": nil,
		"shell.ts": {"multer/index.ts", "repl/index.ts"},
	})
}

func TestPhpReadsTheClassesNoStatementHolds(t *testing.T) {
	lib := func(name string) string { return "<?php\nnamespace Lib;\nclass " + name + " {}\n" }
	files := map[string]string{
		"src/X.php": `<?php
namespace App;
use Lib\{A, B, C, D, E, F, G, H, I};
#[E(repo: F::class)]
class X {
    const Z = H::V;
    private $p = I::W;
    public function __construct(public readonly A $a = new B()) {}
    public function m() {
        $f = static function (C $c) { return 1; };
        $g = fn (G $g) => 1;
        return (new class extends D {});
    }
}
`,
	}
	var want []string
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I"} {
		files["lib/"+name+".php"] = lib(name)
		want = append(want, "lib/"+name+".php")
	}
	expect(t, imports(t, files), map[string][]string{"src/X.php": want})
}

func TestPhpResolvesAnUnqualifiedNameInItsNamespace(t *testing.T) {
	graph := imports(t, map[string]string{
		"src/Exception/InvalidArgumentException.php": "<?php\nnamespace App\\Exception;\nclass InvalidArgumentException extends \\InvalidArgumentException {}\n",
		"src/Exception/NotFound.php":                 "<?php\nnamespace App\\Exception;\nclass NotFound extends InvalidArgumentException {}\n",
	})
	expect(t, graph, map[string][]string{
		"src/Exception/NotFound.php":                 {"src/Exception/InvalidArgumentException.php"},
		"src/Exception/InvalidArgumentException.php": nil,
	})
}

// Found on axum: an item two paths re-export resolved to one or the other
// from one run to the next.
func TestRustReadsTheSameGraphEveryTime(t *testing.T) {
	files := map[string]string{
		"a/Cargo.toml":   "[package]\nname = \"a\"\n",
		"a/src/lib.rs":   "pub mod serve;\npub mod user;\npub use self::serve::serve;\npub use b::serve::serve as other;\n",
		"a/src/serve.rs": "pub use b::serve::{serve, Listener};\npub fn local() {}\n",
		"a/src/user.rs":  "use crate::serve;\nuse crate::serve::Listener;\npub fn run(l: Listener) { serve(l); }\n",
		"b/Cargo.toml":   "[package]\nname = \"b\"\n",
		"b/src/lib.rs":   "pub mod serve;\n",
		"b/src/serve.rs": "pub struct Listener;\npub fn serve(_l: Listener) {}\n",
	}
	first := imports(t, files).Imports
	for i := 0; i < 25; i++ {
		if again := imports(t, files).Imports; !reflect.DeepEqual(first, again) {
			t.Fatalf("run %d read %v, the first read %v", i+2, again, first)
		}
	}
}
