package conformance

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/cpp"
	"github.com/ast-metrics/ast-metrics/internal/engine/csharp"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/ast-metrics/ast-metrics/internal/engine/java"
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
	"github.com/ast-metrics/ast-metrics/internal/engine/python"
	"github.com/ast-metrics/ast-metrics/internal/engine/ruby"
	"github.com/ast-metrics/ast-metrics/internal/engine/rust"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A class is coupled to the imports of its file it names. Writing the name in a
// string is not naming the import: every grammar hands the text of a string out
// as a named leaf, and a list of extensions holding "cpp" would otherwise couple
// its class to whatever import is called cpp.
//
// Each source imports Clock, has a class Uses that uses it and a class Mentions
// that only spells it in a string.
func TestAStringDoesNotCoupleAClassToAnImport(t *testing.T) {
	cases := []struct {
		language string
		runner   engine.Engine
		code     string
	}{
		{"Go", &golang.GolangRunner{}, `package app

import "example.com/demo/Clock"

type Uses struct{ c Clock.Time }

func (u Uses) Now() { Clock.Now() }

type Mentions struct{}

func (m Mentions) Name() string { return "Clock" }
`},
		{"PHP", &php.PhpRunner{}, `<?php
namespace App;

use Vendor\Clock;

class Uses { public function now() { return new Clock(); } }

class Mentions { public function name() { return 'Clock'; } }
`},
		{"Python", &python.PythonRunner{}, `from vendor import Clock

class Uses:
    def now(self):
        return Clock()

class Mentions:
    def name(self):
        return "Clock"
`},
		{"TypeScript", &typescript.TypeScriptRunner{}, `import { Clock } from "./vendor";

class Uses { now() { return new Clock(); } }

class Mentions { name() { return "Clock"; } }
`},
		{"Java", &java.JavaRunner{}, `package app;

import vendor.Clock;

class Uses { Object now() { return new Clock(); } }

class Mentions { String name() { return "Clock"; } }
`},
		{"C#", &csharp.CSharpRunner{}, `using Clock = Vendor.Clock;

namespace App {
    class Uses { object Now() { return new Clock(); } }

    class Mentions { string Name() { return "Clock"; } }
}
`},
		{"Rust", &rust.RustRunner{}, `use vendor::Clock;

struct Uses { c: Clock }

struct Mentions { name: &'static str }

impl Mentions { fn name() -> &'static str { "Clock" } }
`},
		{"C++", &cpp.CppRunner{}, `#include "vendor/Clock.h"

class Uses { Clock now() { return Clock(); } };

class Mentions { const char* name() { return "Clock"; } };
`},
		{"Ruby", &ruby.RubyRunner{}, `class Uses
  def now
    Clock.new
  end
end

class Mentions
  def name
    "Clock"
  end
end
`},
	}

	for _, c := range cases {
		t.Run(c.language, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(c.runner, c.code)
			require.NoError(t, err)

			uses, mentions := classNamed(file, "Uses"), classNamed(file, "Mentions")
			require.NotNil(t, uses)
			require.NotNil(t, mentions)
			if !dependsOn(uses, "Clock") {
				t.Skipf("%s does not couple a class to the imports of its file", c.language)
			}
			assert.False(t, dependsOn(mentions, "Clock"), "a string is not a use of the import")
		})
	}
}

func classNamed(file *pb.File, short string) *pb.StmtClass {
	for _, class := range engine.GetClassesInFile(file) {
		if class.Name != nil && class.Name.Short == short {
			return class
		}
	}
	return nil
}

func dependsOn(class *pb.StmtClass, name string) bool {
	if class.Stmts == nil {
		return false
	}
	for _, dep := range class.Stmts.StmtExternalDependencies {
		if dep.ClassName == name {
			return true
		}
	}
	return false
}
