package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax Ruby gained since 3.0, with the version that added it.
// syntax_corpus_test.go reads the same ground with the bare grammar, down to
// the lexical oddities a real project holds; these cases add what the file must
// still declare once read.
func TestModernRubySyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &RubyRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "endless method (3.0)",
			Code: `class Version
  def initialize(number) = @number = number

  def number = @number

  def self.latest = new("4.0")
end
`,
			Classes:   []string{"Version"},
			Functions: []string{"initialize", "number", "latest"},
		},
		{
			Name: "pattern matching (3.0)",
			Code: `class Router
  def dispatch(command)
    case command
    in {name: String => name, **rest}
      name
    in [verb, *arguments] if verb == "run"
      arguments
    in Integer | Float => number
      number
    else
      nil
    end
  end
end
`,
			Classes:   []string{"Router"},
			Functions: []string{"dispatch"},
		},
		{
			Name: "rightward assignment and one-line pattern (3.0)",
			Code: `class Reader
  def read(row)
    row => {name:, size:}
    return size if row in {kind: "file"}

    name
  end
end
`,
			Classes:   []string{"Reader"},
			Functions: []string{"read"},
		},
		{
			Name: "argument forwarding (3.1)",
			Code: `class Logger
  def log(...)
    write(...)
  end

  def write(*, **, &)
    sink(*, **, &)
  end
end
`,
			Classes:   []string{"Logger"},
			Functions: []string{"log", "write"},
		},
		{
			Name: "hash value omission (3.1)",
			Code: `class Point
  def to_h(x, y)
    {x:, y:}
  end
end
`,
			Classes:   []string{"Point"},
			Functions: []string{"to_h"},
		},
		{
			Name: "no keyword arguments at all (3.2)",
			Code: `class Strict
  def call(positional, **nil)
    positional
  end
end
`,
			Classes:   []string{"Strict"},
			Functions: []string{"call"},
		},
		{
			Name: "implicit block parameter it (3.4)",
			Code: `class Labels
  def all(rows)
    rows.map { it.to_s.strip }
  end
end
`,
			Classes:   []string{"Labels"},
			Functions: []string{"all"},
		},
		{
			Name: "no positional arguments at all (4.0)",
			Code: `class Keywords
  def call(*nil, name:)
    name
  end
end
`,
			Classes:   []string{"Keywords"},
			Functions: []string{"call"},
		},
	})
}
