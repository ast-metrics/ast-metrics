package python

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax Python gained since 3.8, with the version that added it.
func TestModernPythonSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &PythonRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "assignment expression (3.8)",
			Code: `def read(stream):
    while (chunk := stream.read(1024)):
        yield chunk
`,
			Functions: []string{"read"},
		},
		{
			Name: "positional-only parameters (3.8)",
			Code: `def divide(numerator, denominator, /, *, rounding="half-up"):
    return numerator / denominator
`,
			Functions: []string{"divide"},
		},
		{
			Name: "match statement (3.10)",
			Code: `class Router:
    def dispatch(self, command):
        match command:
            case {"name": str(name), **rest}:
                return name
            case [verb, *arguments] if verb == "run":
                return arguments
            case Command(target=target) | Alias(target=target):
                return target
            case _:
                return None
`,
			Classes:   []string{"Router"},
			Functions: []string{"dispatch"},
		},
		{
			Name: "parenthesized context managers (3.10)",
			Code: `def copy(source, destination):
    with (
        open(source) as read_from,
        open(destination, "w") as write_to,
    ):
        write_to.write(read_from.read())
`,
			Functions: []string{"copy"},
		},
		{
			Name: "except* over an exception group (3.11)",
			Code: `def collect(run):
    try:
        run()
    except* ValueError as errors:
        return errors.exceptions
    except* (KeyError, IndexError):
        return []
`,
			Functions: []string{"collect"},
		},
		{
			Name: "type parameters, PEP 695 (3.12)",
			Code: `type Pairs[K, V] = dict[K, list[V]]


class Repository[T]:
    def all(self) -> list[T]:
        return []


def first[T](items: list[T]) -> T | None:
    return items[0] if items else None
`,
			Classes:   []string{"Repository"},
			Functions: []string{"all", "first"},
		},
		{
			Name: "quotes reused inside an f-string, PEP 701 (3.12)",
			Code: `def label(row):
    return f"{row["name"]} ({row["kind"]})"
`,
			Functions: []string{"label"},
		},
		{
			Name: "type parameter defaults, PEP 696 (3.13)",
			Code: `class Cache[K, V = str]:
    def get(self, key: K) -> V | None:
        return None
`,
			Gap: "tree-sitter-python 0.25.0 reads the type parameter list of PEP 695, but not a default on one",
		},
		{
			Name: "except without parentheses, PEP 758 (3.14)",
			Code: `def read(path):
    try:
        return open(path).read()
    except OSError, ValueError:
        return ""
`,
			Functions: []string{"read"},
		},
		{
			Name: "template string, PEP 750 (3.14)",
			Code: `def greet(name):
    return t"Hello {name}"
`,
			Functions: []string{"greet"},
		},
	})
}
