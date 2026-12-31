package conformance

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

// Cohesion uses calls to sibling methods. Include a call on an unrelated
// object to document which adapters retain the receiver in the raw data.
func TestCallsOnCurrentObject(t *testing.T) {
	sources := map[string]string{
		langGo:     "package p\ntype C struct{}\nfunc (c C) reset() {}\nfunc (c C) f(other C) { c.reset(); other.reset() }",
		langPHP:    "<?php\nclass C {\n function reset() {}\n function f($other) { $this->reset(); $other->reset(); }\n}",
		langTS:     "class C {\n reset() {}\n f(other: C) { this.reset(); other.reset(); }\n}",
		langPython: "class C:\n    def reset(self): pass\n    def f(self, other):\n        self.reset()\n        other.reset()",
		langJava:   "class C {\n void reset() {}\n void f(C other) { this.reset(); other.reset(); }\n}",
		langCSharp: "class C {\n void reset() {}\n void f(C other) { this.reset(); other.reset(); }\n}",
		langRust:   "struct C;\nimpl C {\n fn reset(&self) {}\n fn f(&self, other: &C) { self.reset(); other.reset(); }\n}",
		langRattle: "struct C;\nimpl C {\n fn reset(&self) {}\n fn f(&self, other: &C) { self.reset(); other.reset(); }\n}",
		langCpp:    "class C {\n void reset() {}\n void f(C &other) { this->reset(); other.reset(); }\n};",
		langRuby:   "class C\n def reset()\n end\n def f(other)\n  self.reset()\n  other.reset()\n end\nend",
	}
	for _, lang := range allLanguages {
		t.Run(lang, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(runnerFor(lang), sources[lang]+"\n")
			require.NoError(t, err)
			require.Empty(t, file.Errors)
			fn := findFunction(file.Stmts, "f", map[*pb.Stmts]bool{})
			require.NotNil(t, fn)
			want := []string{"this.reset"}
			switch lang {
			case langPHP:
				want = append(want, "other.reset")
			case langRuby:
				want = []string{"reset", "reset"} // Ruby reports bare names for both receivers.
			}
			var got []string
			for _, call := range fn.MethodCalls {
				got = append(got, call.Name)
			}
			require.Equal(t, want, got)
		})
	}
}

// A nested function, a field access and a call through a collaborator
// must not make f appear to call a sibling method.
func TestSelfCallsStayInsideTheirMethod(t *testing.T) {
	for lang, src := range map[string]string{
		langPython: "class C:\n    def f(self):\n        def nested():\n            self.hidden()\n        self.client.fetch()\n        return self.reset\n",
		langRust:   "struct C;\nimpl C { fn f(&self){ fn nested(c: &C) { c.hidden(); } self.client.fetch(); let name = self.reset; } fn next(&self) { self.reset(); } }\n",
		langRattle: "struct C;\nimpl C { fn f(&self){ fn nested(c: &C) { c.hidden(); } self.client.fetch(); let name = self.reset; } fn next(&self) { self.reset(); } }\n",
	} {
		t.Run(lang, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(runnerFor(lang), src)
			require.NoError(t, err)
			require.Empty(t, file.Errors)
			fn := findFunction(file.Stmts, "f", map[*pb.Stmts]bool{})
			require.NotNil(t, fn)
			require.Empty(t, fn.MethodCalls)
		})
	}
}

// A closure keeps the object of the method that holds it.
func TestSelfCallsInsideClosures(t *testing.T) {
	for lang, src := range map[string]string{
		langTS:     "class C {\n reset() {}\n f(xs: number[]) { xs.map(x => this.reset()); }\n}\n",
		langPython: "class C:\n    def f(self, xs):\n        return map(lambda x: self.reset(), xs)\n",
		langRust:   "struct C;\nimpl C { fn f(&self, xs: Vec<u8>) { xs.iter().for_each(|x| self.reset()); } }\n",
		langRattle: "struct C;\nimpl C { fn f(&self, xs: Vec<u8>) { xs.iter().for_each(|x| self.reset()); } }\n",
	} {
		t.Run(lang, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(runnerFor(lang), src)
			require.NoError(t, err)
			require.Empty(t, file.Errors)
			fn := findFunction(file.Stmts, "f", map[*pb.Stmts]bool{})
			require.NotNil(t, fn)
			var got []string
			for _, call := range fn.MethodCalls {
				got = append(got, call.Name)
			}
			require.Contains(t, got, "this.reset")
		})
	}
}
