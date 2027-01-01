package php

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// One case per syntax PHP gained since 8.4, with the version that added it.
func TestModernPhpSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &PhpRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "property hooks (8.4)",
			Code: `<?php
class User {
    public string $name {
        get => ucfirst($this->raw);
        set (string $value) { $this->raw = trim($value); }
    }
    private string $raw = '';
}`,
			Classes: []string{"User"},
		},
		{
			Name: "asymmetric visibility (8.4)",
			Code: `<?php
class Order {
    public private(set) string $reference = '';
    public function __construct(public protected(set) int $total) {}
}`,
			Classes:   []string{"Order"},
			Functions: []string{"__construct"},
		},
		{
			Name: "final promoted property (8.4)",
			Code: `<?php
class Order {
    public function __construct(final public string $reference) {}
}`,
			Classes:   []string{"Order"},
			Functions: []string{"__construct"},
		},
		{
			Name: "new without parentheses (8.4)",
			Code: `<?php
function build(): string { return new Formatter()->format('x'); }`,
			Functions: []string{"build"},
		},
		{
			Name: "pipe operator (8.5)",
			Code: `<?php
function slug(string $title): string {
    return $title |> trim(...) |> strtolower(...);
}`,
			Functions: []string{"slug"},
		},
		{
			Name: "partial function application (8.6)",
			Code: `<?php
function supported(array $versions): array {
    $atLeast = version_compare(?, '8.6', '>=');
    return array_filter($versions, $atLeast);
}`,
			Functions: []string{"supported"},
		},
		{
			Name: "readonly property defaults (8.6)",
			Code: `<?php
readonly class Config {
    public string $parser = 'tree-sitter';
    public function name(): string { return $this->parser; }
}`,
			Classes:   []string{"Config"},
			Functions: []string{"name"},
		},
		{
			Name: "parameter doc comments (8.6)",
			Code: `<?php
function send(
    /** The address the message goes to. */ string $to,
    /** @var list<string> */ array $copies = [],
): bool { return true; }`,
			Functions: []string{"send"},
		},
		{
			Name: "clone with arguments (8.6)",
			Code: `<?php
class Money {
    public function __construct(public readonly int $amount) {}
    public function withAmount(int $amount): static { return clone($this, ['amount' => $amount]); }
}`,
			Classes:   []string{"Money"},
			Functions: []string{"__construct", "withAmount"},
		},
	})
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
