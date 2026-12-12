package analyzer

import (
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtremesAndTotalOfASingleFile(t *testing.T) {
	class := func(name string, ifs int) string {
		return "class " + name + " { function m($a) { " + strings.Repeat("if ($a) { echo 1; } ", ifs) + "} }\n"
	}
	file, err := engine.CreateTestFileWithCode(&php.PhpRunner{}, "<?php\n"+class("A", 4)+class("B", 0)+class("C", 1))
	require.NoError(t, err)
	combined := NewAggregator(AnalyzeFiles([]*pb.File{file}, nil), nil).Aggregates().Combined

	for name, result := range map[string]AggregateResult{"method": combined.CyclomaticComplexityPerMethod, "class": combined.CyclomaticComplexityPerClass} {
		assert.Equal(t, 1.0, result.Min, "min per %s", name)
		assert.Equal(t, 5.0, result.Max, "max per %s", name)
	}
	// 5 + 1 + 2: a class adds nothing to what its methods already count
	assert.Equal(t, 8.0, combined.CyclomaticComplexity.Sum)
}

func TestMergingKeepsAMinimumOfZero(t *testing.T) {
	var into, low, high, empty AggregateResult
	low.observe(0)
	low.observe(4)
	high.observe(7)
	for _, chunk := range []AggregateResult{empty, high, low, empty} {
		mergeAggregateResults(&into, chunk)
	}
	assert.Equal(t, AggregateResult{Sum: 11, Min: 0, Max: 7, Counter: 3}, into)
}

func TestFilesAreCountedPerLanguage(t *testing.T) {
	var files []*pb.File
	for _, language := range []string{"Go", "PHP", "Go"} {
		files = append(files, &pb.File{Path: "a", ProgrammingLanguage: language, Stmts: &pb.Stmts{Analyze: &pb.Analyze{}}})
	}
	combined := NewAggregator(files, nil).Aggregates().Combined
	assert.Equal(t, map[string]int{"Go": 2, "PHP": 1}, combined.ProgrammingLanguages)
}
