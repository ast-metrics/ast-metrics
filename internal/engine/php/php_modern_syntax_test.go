package php

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A syntax the grammar cannot read costs more than the construct itself: the
// error node swallows the declarations around it, and the file loses metrics it
// should have. These cover the syntax added since PHP 8.4, one case per
// language feature, and check both that the file parses and that what it
// declares is still found.
func TestPhpSyntaxUpToPhp86IsUnderstood(t *testing.T) {
	cases := map[string]struct {
		code      string
		classes   []string
		functions []string
	}{
		"property hooks (8.4)": {
			code: `<?php
class User {
    public string $name {
        get => ucfirst($this->raw);
        set (string $value) { $this->raw = trim($value); }
    }
    private string $raw = '';
}`,
			classes: []string{"User"},
		},
		"asymmetric visibility (8.4)": {
			code: `<?php
class Order {
    public private(set) string $reference = '';
    public function __construct(public protected(set) int $total) {}
}`,
			classes:   []string{"Order"},
			functions: []string{"Order::__construct"},
		},
		"new without parentheses (8.4)": {
			code: `<?php
function build(): string { return new Formatter()->format('x'); }`,
			functions: []string{"build"},
		},
		"pipe operator (8.5)": {
			code: `<?php
function slug(string $title): string {
    return $title |> trim(...) |> strtolower(...);
}`,
			functions: []string{"slug"},
		},
		"partial function application (8.6)": {
			code: `<?php
function supported(array $versions): array {
    $atLeast = version_compare(?, '8.6', '>=');
    return array_filter($versions, $atLeast);
}`,
			functions: []string{"supported"},
		},
		"readonly property defaults (8.6)": {
			code: `<?php
readonly class Config {
    public string $parser = 'tree-sitter';
    public function name(): string { return $this->parser; }
}`,
			classes:   []string{"Config"},
			functions: []string{"Config::name"},
		},
		"parameter doc comments (8.6)": {
			code: `<?php
function send(
    /** The address the message goes to. */ string $to,
    /** @var list<string> */ array $copies = [],
): bool { return true; }`,
			functions: []string{"send"},
		},
		"clone with arguments (8.6)": {
			code: `<?php
class Money {
    public function __construct(public readonly int $amount) {}
    public function withAmount(int $amount): static { return clone($this, ['amount' => $amount]); }
}`,
			classes:   []string{"Money"},
			functions: []string{"Money::__construct", "Money::withAmount"},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(&PhpRunner{}, c.code)
			require.NoError(t, err)
			assert.Empty(t, file.Errors, "the file must parse")

			var classes, functions []string
			for _, class := range file.Stmts.StmtClass {
				classes = append(classes, class.Name.Qualified)
				for _, fn := range class.Stmts.StmtFunction {
					functions = append(functions, fn.Name.Qualified)
				}
			}
			for _, fn := range file.Stmts.StmtFunction {
				functions = append(functions, fn.Name.Qualified)
			}
			assert.Equal(t, c.classes, classes)
			assert.Equal(t, c.functions, functions)
		})
	}
}

// Parsing is not enough: a placeholder read as an error node may still leave
// the declarations in place while the function loses what it holds. The method
// below mixes the 8.6 constructs with a branch, and its metrics are those of
// the same method written without them.
func TestPhp86PlaceholdersKeepTheMetricsOfTheFunction(t *testing.T) {
	code := `<?php
final readonly class Version {
    public string $minimum = '8.6';
    public function supported(array $versions): array {
        $atLeast = version_compare(?, $this->minimum, '>=');
        $count = count(...);
        if ($count($versions) === 0) {
            return [];
        }
        return array_filter($versions, $atLeast);
    }
}`
	file, err := engine.CreateTestFileWithCode(&PhpRunner{}, code)
	require.NoError(t, err)
	require.Empty(t, file.Errors, "the file must parse")
	analyzer.AnalyzeFile(file)

	require.Len(t, file.Stmts.StmtClass, 1)
	class := file.Stmts.StmtClass[0]
	assert.Equal(t, []string{"minimum"}, operandNames(class.Operands), "the readonly property with a default is declared")

	require.Len(t, class.Stmts.StmtFunction, 1)
	method := class.Stmts.StmtFunction[0]
	assert.Equal(t, int32(2), *method.Stmts.Analyze.Complexity.Cyclomatic)
	assert.Equal(t, int32(5), method.LinesOfCode.LogicalLinesOfCode)
	assert.Equal(t,
		[]string{"versions", "atLeast", "this.minimum", "count", "count", "versions", "versions", "atLeast"},
		operandNames(method.Operands),
		"a placeholder is no operand: nothing is passed in its place yet")

	var operators []string
	for _, operator := range method.Operators {
		operators = append(operators, operator.Name)
	}
	// both placeholders count once, as the ... of a first-class callable
	// always has
	assert.Contains(t, operators, "?")
	assert.Contains(t, operators, "...")
}

func operandNames(operands []*pb.StmtOperand) []string {
	var names []string
	for _, operand := range operands {
		names = append(names, operand.Name)
	}
	return names
}
