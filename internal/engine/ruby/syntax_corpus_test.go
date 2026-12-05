package ruby

import (
	"strings"
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Ruby 3.0–4.0+ samples. knownGap: valid Ruby that tree-sitter-ruby still ERRORs on.
var syntaxCases = []struct {
	name      string
	src       string
	wantError bool // intentionally broken input
	knownGap  bool // valid Ruby that tree-sitter still errors on
}{
	{"def/class/module", "class A\n  def m(x); x; end\nend\nmodule M; end\n", false, false},
	{"if/unless/elsif/else", "def f\n  if a\n  elsif b\n  else\n  end\n  unless c\n  end\nend\n", false, false},
	{"modifier if/unless", "def f\n  return 1 if a\n  x unless b\nend\n", false, false},
	{"while/until/for", "def f\n  while a; end\n  until b; end\n  for i in xs; end\nend\n", false, false},
	{"case/when", "def f(a)\n  case a\n  when 1 then 1\n  when 2, 3 then 2\n  else 0\n  end\nend\n", false, false},
	{"begin/rescue/ensure", "def f\n  begin\n    a\n  rescue E => e\n    e\n  rescue\n    0\n  else\n    1\n  ensure\n    c\n  end\nend\n", false, false},
	{"rescue modifier", "def f\n  a rescue 0\nend\n", false, false},
	{"and/or/&&/||", "def f\n  a and b or c && d || e\nend\n", false, false},
	{"ternary", "def f\n  a ? 1 : 2\nend\n", false, false},
	{"||= &&=", "def f\n  a ||= 1\n  b &&= 2\nend\n", false, false},
	{"blocks/lambdas", "def f\n  xs.map { |x| x }\n  xs.each do |x|; end\n  ->(x) { x }\n  lambda { |x| x }\nend\n", false, false},
	{"require", "require 'json'\nrequire_relative './h'\n", false, false},
	{"singleton class", "class << self\n  def m; end\nend\n", false, false},
	{"heredoc", "def f\n  <<~SQL\n    select 1\n  SQL\nend\n", false, false},
	{"%w/%i/%r", "def f\n  %w[a b]\n  %i[a b]\n  %r{a+}\nend\n", false, false},
	{"safe navigation", "def f\n  a&.b&.c\nend\n", false, false},
	{"kwarg/splat", "def f(a, b: 1, **k, &blk); end\nf(1, b: 2, **h, &b)\n", false, false},
	{"splat forward 3.1", "def f(...)\n  g(...)\nend\n", false, false},
	{"anonymous rest 3.1", "def f(*, **, &)\n  g(*, **, &)\nend\n", false, false},
	{"endless method 3.0", "def f = 1\ndef self.g(x) = x * 2\n", false, false},
	{"numbered params 3.0", "def f\n  xs.map { _1 + _2 }\nend\n", false, false},
	{"pattern case/in 3.0", "def f(a)\n  case a\n  in Integer => n\n    n\n  in [x, y]\n    x\n  in {name:}\n    name\n  else\n    0\n  end\nend\n", false, false},
	{"rightward assign 3.0", "def f\n  1 => x\n  [1,2] => [a,b]\nend\n", false, false},
	{"find pattern 3.0", "def f(a)\n  case a\n  in [*, 1, *]\n    1\n  end\nend\n", false, false},
	{"one-line pattern 3.0", "def f(a)\n  a in Integer\n  a => Integer\nend\n", false, false},
	{"hash value omission 3.1", "def f(a, b)\n  {a:, b:}\nend\n", false, false},
	{"pin operator", "def f(x)\n  case x\n  in ^x\n    1\n  end\nend\n", false, false},
	{"Data.define 3.2", "Point = Data.define(:x, :y)\n", false, false},
	{"it block param 3.4", "def f(xs)\n  xs.map { it * 2 }\nend\n", false, false},
	{"it nested 3.4", "def f\n  [1].each { it; [2].each { it } }\nend\n", false, false},
	{"**nil kwargs 3.2", "def f(**nil); end\n", false, false},
	{"*nil splat 4.0", "def f(*nil); end\nf(*nil)\n", false, false},
	{"leading && 4.0", "def f\n  if a\n    && b\n    1\n  end\nend\n", false, false},
	{"leading && after call 4.0", "def f\n  condition1?\n    && condition2?\nend\n", false, false},
	// Ruby 4.0 Feature #20925
	{"leading || 4.0", "def f\n  a\n    || b\n    || c\nend\n", false, true},
	{"leading || fluent 4.0", "def f\n  legible?\n    || trial?\n    || admin?\nend\n", false, true},
	{"leading || with comment 4.0", "def f\n  a\n    # note\n    || b\nend\n", false, true},
	// Unicode symbol as alias name; seen in sidekiq lib/sidekiq/cli.rb (`alias_method :☠, :exit`).
	{"emoji symbol alias", "class A\n  alias_method :die, :exit\n  alias_method :☠, :exit\nend\n", false, true},
	// Odd global-looking symbols; rubocop Style/PerlBackrefs (`:$'`) and Style/SpecialGlobalVars (`:$:`, `:$"`, `:$\`).
	{"symbol dollar-quote", "x = :$'\n", false, true},
	{"symbol dollar-colon", "h = { :$: => 1 }\n", false, true},
	{"symbol dollar-dquote", "h = { :$\" => 1 }\n", false, true},
	{"symbol dollar-backslash", "h = { :$\\ => 1 }\n", false, true},
	// Endless method whose RHS is a statement (`raise`); discourse json_api_kit VersionChange.
	{"endless raise", "def f = raise 'x'\n", false, true},
	{"endless raise with args", "def f = raise NotImplementedError, 'x'\n", false, true},
	{"leading and/or 4.0", "def f\n  a\n    and b\n    or c\nend\n", false, false},
	{"or return 4.0", "def f\n  some.calculation\n    or return\nend\n", false, false},
	{"refinements", "module M\n  refine String do\n    def shout; upcase; end\n  end\nend\n", false, false},
	{"nested const path", "class Foo::Bar < Baz::Qux\n  X = A::B\nend\n", false, false},
	{"=begin/=end", "=begin\ndoc\n=end\ndef f; 1; end\n", false, false},
	{"binary string", "def f\n  \"\\x1F\\x8B\"\nend\n", false, false},
	{"encoding magic", "# encoding: utf-8\n日本語 = 1\n", false, false},
	{"%q/%Q", "def f\n  %q{a'b}\n  %Q{a#{1}}\nend\n", false, false},
	{"command call", "def f\n  puts a, b\nend\n", false, false},
	{"flip-flop", "def f\n  if a..b; end\nend\n", false, false},
	{"defined?", "def f\n  defined?(x)\nend\n", false, false},
	{"alias/undef", "class A\n  alias b a\n  undef a\nend\n", false, false},
	{"BEGIN/END", "BEGIN { 1 }\nEND { 2 }\n", false, false},
	{"multi assign", "def f\n  a, b = 1, 2\n  a, *b, c = xs\nend\n", false, false},
	{"pattern alt 3.0", "def f(x)\n  case x\n  in 1 | 2\n    1\n  end\nend\n", false, false},
	{"as pattern", "def f(x)\n  case x\n  in Integer => n\n    n\n  end\nend\n", false, false},
	{"array pattern parens", "def f(x)\n  case x\n  in Integer(n)\n    n\n  end\nend\n", false, false},
	{"error recovery", "def f(\n", true, false},
}

func TestTreeSitterSyntaxCorpus(t *testing.T) {
	lang := grammar()
	parser := sitter.NewParser()
	parser.SetLanguage(lang)
	t.Cleanup(func() { parser.Close() })

	var gaps []string
	for _, c := range syntaxCases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			tree := parser.Parse([]byte(c.src), nil)
			if tree == nil {
				t.Fatalf("Parse returned nil tree")
			}
			t.Cleanup(func() { tree.Close() })
			root := tree.RootNode()
			if root == nil {
				t.Fatalf("nil root")
			}
			errs := countErrorNodes(root)
			hasErr := root.HasError() || errs > 0
			switch {
			case c.wantError:
				if !hasErr {
					t.Fatalf("expected ERROR recovery on broken input")
				}
			case c.knownGap:
				if !hasErr {
					t.Fatalf("known gap no longer errors; remove knownGap flag")
				}
				gaps = append(gaps, c.name)
				if root.Kind() == "" {
					t.Fatalf("empty root kind on known gap")
				}
			default:
				if hasErr {
					t.Errorf("tree-sitter-ruby reported ERROR/missing (%d nodes); sexp=%s", errs, truncate(root.ToSexp(), 200))
				}
			}
		})
	}
	if len(gaps) > 0 {
		t.Logf("documented tree-sitter-ruby gaps (%d): %s", len(gaps), strings.Join(gaps, ", "))
	}
}

// Ruby 4.0 leading and/or: no ERROR, but misparsed as calls (Feature #20925).
func TestLeadingAndOrSilentMisparse(t *testing.T) {
	src := []byte("def f\n  a\n    and b\n    or c\nend\n")
	parser := sitter.NewParser()
	parser.SetLanguage(grammar())
	t.Cleanup(func() { parser.Close() })
	tree := parser.Parse(src, nil)
	t.Cleanup(func() { tree.Close() })
	root := tree.RootNode()
	if root.HasError() {
		t.Fatalf("unexpected ERROR; this case is a silent misparse, not an error node")
	}
	sexp := root.ToSexp()
	if !strings.Contains(sexp, "(call") {
		t.Fatalf("expected leading and/or to be misparsed as call; sexp=%s", sexp)
	}
	if strings.Contains(sexp, `(binary`) && strings.Contains(sexp, `"and"`) {
		t.Fatalf("grammar now parses leading and as binary; update this characterization")
	}
}

func countErrorNodes(n *sitter.Node) int {
	if n == nil {
		return 0
	}
	c := 0
	if n.IsError() || n.Kind() == "ERROR" || n.IsMissing() {
		c++
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		c += countErrorNodes(n.Child(i))
	}
	return c
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
