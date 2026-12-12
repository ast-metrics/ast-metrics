package engine

import (
	"fmt"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
)

func TestDependenciesKeepTheOrderOfTheSource(t *testing.T) {
	file := &pb.File{Stmts: &pb.Stmts{}}
	var want []string
	for i := range 50 {
		name := fmt.Sprintf("pkg%d", i)
		want = append(want, name)
		file.Stmts.StmtExternalDependencies = append(file.Stmts.StmtExternalDependencies, &pb.StmtExternalDependency{Namespace: name})
	}
	var got []string
	for _, dependency := range GetDependenciesInFile(file) {
		got = append(got, dependency.Namespace)
	}
	assert.Equal(t, want, got)
}
