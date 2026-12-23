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

// Java needs no import for a class of the same package: it is a dependency
// all the same, wherever the name is written.
func TestJavaResolvesANameInItsPackage(t *testing.T) {
	graph := imports(t, map[string]string{
		"src/shop/Cart.java": "package shop;\n\nimport billing.Invoice;\n\n@Audited(Level.HIGH)\npublic class Cart {\n" +
			"    private Price total;\n    Invoice bill() { return Invoices.of(this, Rounding::half); }\n" +
			"    static class Line {}\n}\n",
		"src/shop/Price.java":      "package shop;\n\npublic class Price {}\n",
		"src/shop/Invoices.java":   "package shop;\n\nclass Invoices { static billing.Invoice of(Object o, Object r) { return null; } }\n",
		"src/shop/Rounding.java":   "package shop;\n\nclass Rounding { static int half(int x) { return x; } }\n",
		"src/shop/Audited.java":    "package shop;\n\npublic @interface Audited { Level value(); }\n",
		"src/shop/Level.java":      "package shop;\n\npublic enum Level { HIGH }\n",
		"src/billing/Invoice.java": "package billing;\n\npublic class Invoice {}\n",
		"src/billing/Price.java":   "package billing;\n\npublic class Price {}\n",
		// Line is Holder.Line: Cart's own Line is not this one, and nothing
		// in shop reaches it by the name of the package.
		"src/shop/Holder.java": "package shop;\n\npublic class Holder {\n    static class Line {}\n    static class Invoice {}\n}\n",
	})
	expect(t, graph, map[string][]string{
		"src/shop/Cart.java":     {"src/billing/Invoice.java", "src/shop/Audited.java", "src/shop/Invoices.java", "src/shop/Level.java", "src/shop/Price.java", "src/shop/Rounding.java"},
		"src/shop/Invoices.java": {"src/billing/Invoice.java"},
		"src/shop/Audited.java":  {"src/shop/Level.java"},
	})
}

// A static import of a member of a nested type is declared by the file of
// the outermost type.
func TestJavaFollowsAStaticImportThroughNestedTypes(t *testing.T) {
	graph := imports(t, map[string]string{
		"src/api/TestInstance.java": "package api;\n\npublic @interface TestInstance {\n    enum Lifecycle { PER_CLASS, PER_METHOD }\n}\n",
		"src/engine/Runner.java":    "package engine;\n\nimport static api.TestInstance.Lifecycle.PER_CLASS;\n\npublic class Runner { Object mode = PER_CLASS; }\n",
	})
	expect(t, graph, map[string][]string{"src/engine/Runner.java": {"src/api/TestInstance.java"}})
}

// A C# using names a namespace: what a file depends on is the types it
// names there, in its own namespace and in those that enclose it.
func TestCSharpResolvesTheTypesAFileNames(t *testing.T) {
	graph := imports(t, map[string]string{
		"Shop/Cart/Basket.cs": "using System;\nusing Shop.Billing;\nusing Shop.Extensions;\n\nnamespace Shop.Cart\n{\n" +
			"    [Audited(Level.High)]\n    public class Basket : BaseBasket\n    {\n" +
			"        private readonly Price _total;\n" +
			"        public Invoice Bill() { return factory.Create<Receipt>(this).Rounded(); }\n" +
			"    }\n}\n",
		"Shop/Cart/BaseBasket.cs":       "namespace Shop.Cart\n{\n    public class BaseBasket {}\n}\n",
		"Shop/Cart/Price.cs":            "namespace Shop.Cart;\n\npublic class Price {}\n",
		"Shop/Level.cs":                 "namespace Shop;\n\npublic enum Level { High }\n",
		"Shop/AuditedAttribute.cs":      "namespace Shop;\n\npublic class AuditedAttribute : System.Attribute { public AuditedAttribute(Level l) {} }\n",
		"Shop/Billing/Invoice.cs":       "namespace Shop.Billing;\n\npublic class Invoice {}\n",
		"Shop/Billing/Receipt.cs":       "namespace Shop.Billing;\n\npublic class Receipt {}\n",
		"Shop/Billing/Refund.cs":        "namespace Shop.Billing;\n\npublic class Refund {}\n",
		"Shop/Extensions/Rounding.cs":   "namespace Shop.Extensions;\n\npublic static class Rounding { public static object Rounded(this object o) { return o; } }\n",
		"Shop/Extensions/Formatting.cs": "namespace Shop.Extensions;\n\npublic static class Formatting { public static string Shown(this object o) { return \"\"; } }\n",
		"Shop/Other/Price.cs":           "namespace Shop.Other;\n\npublic class Price {}\n",
	})
	expect(t, graph, map[string][]string{
		// Refund is in a namespace the file uses and is not named: no
		// dependency. Nothing of Shop.Extensions is named, and its methods
		// are called without naming their class: all of it counts.
		"Shop/Cart/Basket.cs": {
			"Shop/AuditedAttribute.cs", "Shop/Billing/Invoice.cs", "Shop/Billing/Receipt.cs", "Shop/Cart/BaseBasket.cs", "Shop/Cart/Price.cs",
			"Shop/Extensions/Formatting.cs", "Shop/Extensions/Rounding.cs", "Shop/Level.cs",
		},
		"Shop/AuditedAttribute.cs": {"Shop/Level.cs"},
	})
}

// An import of Go names a package: the dependency is the files that
// declare what is used of it, and the files of a package depend on each
// other without importing anything.
func TestGoResolvesTheNamesAFileUses(t *testing.T) {
	graph := imports(t, map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.22\n",
		"cart/cart.go": "package cart\n\nimport (\n\t\"example.com/shop/money\"\n\tlog \"example.com/shop/logging\"\n)\n\n" +
			"func Total() money.Amount {\n\tlog.Info(\"total\")\n\treturn money.Zero().Add(subtotal())\n}\n",
		"cart/lines.go":      "package cart\n\nimport \"example.com/shop/money\"\n\nfunc subtotal() money.Amount { return money.Zero() }\n",
		"cart/unused.go":     "package cart\n\nfunc other() int { return 1 }\n",
		"money/amount.go":    "package money\n\ntype Amount struct{ cents int }\n\nfunc Zero() Amount { return Amount{} }\n",
		"money/math.go":      "package money\n\nfunc (a Amount) Add(b Amount) Amount { return Amount{a.cents + b.cents} }\n",
		"money/currency.go":  "package money\n\ntype Currency string\n",
		"logging/logging.go": "package logging\n\nfunc Info(message string) {}\n",
		"logging/levels.go":  "package logging\n\nconst Debug = 0\n",
	})
	if len(graph.GoPackageImports) > 0 {
		t.Errorf("unexpected package imports: %v", graph.GoPackageImports)
	}
	expect(t, graph, map[string][]string{
		// Amount and Zero are in amount.go, and Add, which cart.go calls,
		// in math.go; currency.go and levels.go are not used, nor unused.go.
		"cart/cart.go": {"cart/lines.go", "logging/logging.go", "money/amount.go", "money/math.go"},
		// lines.go calls no method of Amount: math.go is not its concern.
		"cart/lines.go":  {"money/amount.go"},
		"money/math.go":  {"money/amount.go"},
		"cart/unused.go": nil,
	})
}

// What cannot be placed keeps the whole package: an import for its side
// effects names nothing.
func TestGoKeepsThePackageWhenNoNameSaysWhichFile(t *testing.T) {
	graph := imports(t, map[string]string{
		"go.mod":            "module example.com/shop\n\ngo 1.22\n",
		"main.go":           "package main\n\nimport _ \"example.com/shop/drivers\"\n\nfunc main() {}\n",
		"drivers/pg.go":     "package drivers\n\nfunc init() {}\n",
		"drivers/sqlite.go": "package drivers\n\nfunc init() {}\n",
	})
	if !graph.GoPackageImports["main.go"]["drivers"] {
		t.Error("expected a package import for drivers")
	}
	expect(t, graph, map[string][]string{"main.go": {"drivers/pg.go", "drivers/sqlite.go"}})
}

// Two packages of the same name, one of them the standard library's under
// another name: the go.mod says which import is the directory.
func TestGoTellsAnImportByItsPath(t *testing.T) {
	graph := imports(t, map[string]string{
		"go.mod":         "module example.com/m\n\ngo 1.22\n",
		"main.go":        "package main\n\nimport (\n\tstderrors \"errors\"\n\n\t\"example.com/m/errors\"\n\tagain \"example.com/m/lib\"\n\t\"example.com/m/lib\"\n)\n\nfunc main() {\n\t_ = stderrors.New(\"x\")\n\t_ = stderrors.Is(nil, nil)\n\t_ = errors.Wrap(nil)\n\tlib.A()\n\tagain.B()\n}\n",
		"errors/new.go":  "package errors\n\nfunc New(s string) error { return nil }\n\nfunc Is(a, b error) bool { return false }\n",
		"errors/wrap.go": "package errors\n\nfunc Wrap(err error) error { return err }\n",
		"lib/a.go":       "package lib\n\nfunc A() {}\n",
		"lib/b.go":       "package lib\n\nfunc B() {}\n",
		"lib/c.go":       "package lib\n\nfunc C() {}\n",
	})
	expect(t, graph, map[string][]string{"main.go": {"errors/wrap.go", "lib/a.go", "lib/b.go"}})
}

// A method is reached through the variable or the method that gives its
// type, which the file never names.
func TestGoFollowsWhatAValueIs(t *testing.T) {
	graph := imports(t, map[string]string{
		"go.mod":         "module example.com/m\n\ngo 1.22\n",
		"main.go":        "package main\n\nimport \"example.com/m/reg\"\n\nfunc main() {\n\treg.Default.Run()\n\treg.New().Builder().Build()\n}\n",
		"reg/type.go":    "package reg\n\ntype Registry struct{}\n\ntype Builder struct{}\n",
		"reg/var.go":     "package reg\n\nvar Default = &Registry{}\n",
		"reg/new.go":     "package reg\n\nfunc New() *Registry { return &Registry{} }\n",
		"reg/run.go":     "package reg\n\nfunc (r *Registry) Run() {}\n",
		"reg/builder.go": "package reg\n\nfunc (r *Registry) Builder() *Builder { return &Builder{} }\n",
		"reg/build.go":   "package reg\n\nfunc (b *Builder) Build() {}\n",
		"reg/unused.go":  "package reg\n\nfunc (b *Builder) Reset() {}\n",
	})
	expect(t, graph, map[string][]string{"main.go": {"reg/build.go", "reg/builder.go", "reg/new.go", "reg/run.go", "reg/type.go", "reg/var.go"}})
}

// A class that bears the name of its namespace does not catch the usings
// of the namespaces under it.
func TestCSharpDoesNotTakeANamespaceForTheClassOfItsName(t *testing.T) {
	graph := imports(t, map[string]string{
		"Game.cs":         "namespace Tetris\n{\n    public class Tetris\n    {\n        public int Score;\n    }\n}\n",
		"Models/Piece.cs": "namespace Tetris.Models\n{\n    public class Piece\n    {\n        public int Size;\n    }\n}\n",
		"UI/Board.cs":     "using Tetris.Models;\n\nnamespace Tetris.UI\n{\n    public class Board\n    {\n        private Piece current;\n    }\n}\n",
	})
	expect(t, graph, map[string][]string{"UI/Board.cs": {"Models/Piece.cs"}, "Game.cs": nil})
}

func TestRubyResolvesARelativeRequireAndAConstant(t *testing.T) {
	graph := imports(t, map[string]string{
		"lib/shop/cart.rb":    "require \"json\"\nrequire_relative \"item\"\n\nmodule Shop\n  class Cart\n    def total\n      Price.new(1)\n    end\n  end\nend\n",
		"lib/shop/item.rb":    "module Shop\n  class Item\n  end\nend\n",
		"lib/shop/price.rb":   "module Shop\n  class Price\n  end\nend\n",
		"spec/cart_spec.rb":   "require_relative \"../lib/shop/cart\"\n",
		"lib/shop/unused.txt": "not code\n",
	})
	expect(t, graph, map[string][]string{
		"lib/shop/cart.rb":  {"lib/shop/item.rb", "lib/shop/price.rb"},
		"spec/cart_spec.rb": {"lib/shop/cart.rb"},
	})
	if libs := graph.Libraries["lib/shop/cart.rb"]; !reflect.DeepEqual(libs, []string{"json"}) {
		t.Errorf("json alone is a library of cart.rb, got %v", libs)
	}
}

func TestGoTestHelpersAreScopedToOneTestPackage(t *testing.T) {
	root := t.TempDir()
	files := write(t, root, map[string]string{
		"go.mod":                "module example.com/shop\n\ngo 1.22\n",
		"api/helpers_test.go":   "package api\nfunc fixture() int{return 1}\n",
		"api/call_test.go":      "package api\nfunc check()int{return fixture()+fixture()}\n",
		"api/local_test.go":     "package api\nfunc local(){fixture:=func(){}; fixture()}\n",
		"api/external_test.go":  "package api_test\nfunc fixture() int{return 0}\n",
		"other/helpers_test.go": "package api\nfunc fixture() int{return 0}\n",
	})
	normal, err := Parse(root, files, Options{})
	if err != nil {
		t.Fatal(err)
	}
	graph, err := Parse(root, files, Options{TestHelpers: true})
	if err != nil {
		t.Fatal(err)
	}
	expect(t, graph, map[string][]string{"api/call_test.go": {"api/helpers_test.go"}, "api/local_test.go": nil})
	expect(t, normal, map[string][]string{"api/call_test.go": nil})
}
