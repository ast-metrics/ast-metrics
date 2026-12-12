package ruby

import (
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMethodDefinitionSurfaceForms(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
class Widget
  def plain; end
  def self.class_meth; end
  def x=(v); end
  def <=>(other); end
  def f = 1
  def self.g(x) = x
  def fwd(...); end
  def anon(*, **, &); end
  alias copy plain
  class << self
    def eigen; end
  end
end
`)
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	require.Len(t, file.Stmts.StmtClass, 1)
	names := map[string]bool{}
	for _, fn := range engine.GetFunctionsInFile(file) {
		if fn.Name != nil {
			names[fn.Name.Short] = true
		}
	}
	for _, want := range []string{"plain", "class_meth", "x=", "<=>", "f", "g", "fwd", "anon", "eigen"} {
		assert.True(t, names[want], "missing method %q in %v", want, names)
	}
}

func TestModuleClassNestingSurfaceForms(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
module A
  class B
  end
end
class C
  module D
  end
end
class E::F
end
module G::H
end
class << Foo
  def m; end
end
`)
	require.NoError(t, err)
	require.Empty(t, file.Errors)

	nsNames := map[string]bool{}
	for _, ns := range file.Stmts.StmtNamespace {
		collectNS(ns, nsNames)
	}
	assert.True(t, nsNames["A"], "A: %v", nsNames)
	assert.True(t, nsNames["C::D"] || nsNames["D"], "module D under C: %v", nsNames)
	assert.True(t, nsNames["G::H"] || nsNames["H"], "module G::H: %v", nsNames)

	classNames := map[string]string{}
	for _, c := range engine.GetClassesInFile(file) {
		if c.Name != nil {
			classNames[c.Name.Qualified] = c.Name.Short
		}
	}
	assert.Equal(t, "B", classNames["A::B"])
	assert.Equal(t, "C", classNames["C"])
	assert.Equal(t, "F", classNames["E::F"])
	for q, short := range classNames {
		assert.NotEqual(t, "", short, "empty short under %q", q)
	}
}

func collectNS(ns *pb.StmtNamespace, out map[string]bool) {
	if ns == nil || ns.Name == nil {
		return
	}
	out[ns.Name.Qualified] = true
	if ns.Stmts == nil {
		return
	}
	for _, inner := range ns.Stmts.StmtNamespace {
		collectNS(inner, out)
	}
}

func TestRequireSurfaceForms(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
require 'json'
require "yaml"
require(%q{set})
require("pathname")
require 'a', 'b'
Kernel.require 'openssl'
self.require 'cgi'
foo.require 'digest'
require_relative './h'
require_relative("./i")
`)
	require.NoError(t, err)
	require.Empty(t, file.Errors)

	var specs []string
	for _, d := range file.Stmts.StmtExternalDependencies {
		if d.ClassName != "" {
			continue
		}
		specs = append(specs, d.Namespace)
	}
	joined := strings.Join(specs, ",")
	assert.Contains(t, joined, "json")
	assert.Contains(t, joined, "yaml")
	assert.Contains(t, joined, "set")
	assert.Contains(t, joined, "pathname")
	assert.Contains(t, joined, "./h")
	assert.Contains(t, joined, "./i")
	assert.Contains(t, joined, "a")
	assert.Contains(t, joined, "b")
	assert.NotContains(t, joined, "openssl")
	assert.NotContains(t, joined, "cgi")
	assert.NotContains(t, joined, "digest")
}

func TestConstantAndInheritanceDeps(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
class Child < ::Parent
  def m
    Foo
    ::Bar
    Baz::Qux
    A::B::C
  end
end
module M
  X
end
`)
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	require.Len(t, file.Stmts.StmtClass, 1)
	c := file.Stmts.StmtClass[0]
	require.Len(t, c.Extends, 1)
	assert.Equal(t, "Parent", c.Extends[0].Short)
	assert.Equal(t, "Parent", c.Extends[0].Qualified)

	deps := map[string]bool{}
	for _, d := range engine.GetDependenciesInFile(file) {
		full := d.ClassName
		if d.Namespace != "" {
			full = d.Namespace + "::" + d.ClassName
		}
		deps[full] = true
		assert.False(t, strings.HasPrefix(d.ClassName, "::"), "ClassName must be a leaf, got %q", d.ClassName)
		assert.False(t, strings.HasPrefix(d.Namespace, "::"), "Namespace must not start with ::, got %q", d.Namespace)
	}
	assert.True(t, deps["Foo"], "Foo: %v", deps)
	assert.True(t, deps["Bar"], "Bar: %v", deps)
	assert.True(t, deps["Baz::Qux"], "Baz::Qux: %v", deps)
	assert.True(t, deps["A::B::C"], "A::B::C: %v", deps)
	assert.True(t, deps["X"], "module body X: %v", deps)
	assert.True(t, deps["Parent"], "Parent: %v", deps)
}

func TestConstantAssignmentIsNotADependency(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
class Foo
  X = 1
  Y = Bar
  A::B = 2
  C, D = E, F
end
`)
	require.NoError(t, err)
	deps := map[string]bool{}
	for _, d := range engine.GetDependenciesInFile(file) {
		full := d.ClassName
		if d.Namespace != "" {
			full = d.Namespace + "::" + d.ClassName
		}
		deps[full] = true
	}
	assert.False(t, deps["X"], "LHS X must not be a dep: %v", deps)
	assert.False(t, deps["Y"], "LHS Y must not be a dep: %v", deps)
	assert.False(t, deps["A::B"] || deps["B"], "LHS A::B must not be a dep: %v", deps)
	assert.False(t, deps["C"] || deps["D"], "LHS multi-assign must not be deps: %v", deps)
	assert.True(t, deps["Bar"], "RHS Bar: %v", deps)
	assert.True(t, deps["E"], "RHS E: %v", deps)
	assert.True(t, deps["F"], "RHS F: %v", deps)
}

func TestControlFlowDecisions(t *testing.T) {
	cases := []struct {
		name string
		src  string
		min  int32
	}{
		{"unless_modifier", "def f\n  x unless a\nend\n", 2},
		{"while_modifier", "def f\n  x while a\nend\n", 2},
		{"until_modifier", "def f\n  x until a\nend\n", 2},
		{"ternary", "def f\n  a ? 1 : 2\nend\n", 2},
		{"and_or", "def f\n  a and b or c\nend\n", 2},
		{"case_when", "def f(a)\n  case a\n  when 1 then 1\n  when 2 then 2\n  else 0\n  end\nend\n", 3},
		{"case_in", "def f(a)\n  case a\n  in 1 then 1\n  in 2 then 2\n  else 0\n  end\nend\n", 3},
		{"rescue_mod", "def f\n  a rescue 0\nend\n", 2},
		{"begin_rescue", "def f\n  begin\n    a\n  rescue E\n    0\n  ensure\n    c\n  end\nend\n", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(&RubyRunner{}, c.src)
			require.NoError(t, err)
			analyzer.AnalyzeFile(file)
			fn := engine.GetFunctionsInFile(file)
			require.Len(t, fn, 1)
			got := fn[0].Stmts.Analyze.Complexity.GetCyclomatic()
			assert.GreaterOrEqual(t, got, c.min, "cyclomatic")
		})
	}
}

func TestBodyPositionBareExprIsLLOC(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  Foo\n  1\n  nil\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.GreaterOrEqual(t, fn[0].LinesOfCode.LogicalLinesOfCode, int32(3))
}

func TestReopenClassKeepsBothMethodSets(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
class Foo
  def a; end
end
class Foo
  def b; end
end
`)
	require.NoError(t, err)
	require.Len(t, file.Stmts.StmtClass, 2)
	classes := engine.GetClassesInFile(file)
	require.Len(t, classes, 2)
	names := map[string]bool{}
	for _, fn := range engine.GetFunctionsInFile(file) {
		names[fn.Name.Short] = true
	}
	assert.True(t, names["a"])
	assert.True(t, names["b"])
}

func TestLeadingOrGapDoesNotCrashMetrics(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  a\n    || b\n    || c\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.NotEmpty(t, fn)
	assert.GreaterOrEqual(t, fn[0].Stmts.Analyze.Complexity.GetCyclomatic(), int32(1))
}

func TestLeadingAndOrUndercountsComplexity(t *testing.T) {
	// Documented silent misparse (Feature #20925): leading and/or become calls.
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  a\n    and b\n    or c\nend\n")
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(1), fn[0].Stmts.Analyze.Complexity.GetCyclomatic(),
		"characterization: silent misparse yields base complexity only")
}
