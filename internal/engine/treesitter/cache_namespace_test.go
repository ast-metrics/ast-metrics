package treesitter

import (
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

func TestNamespaceRoundTripKeepsOrderAndAliases(t *testing.T) {
	a, b := &pb.StmtFunction{}, &pb.StmtFunction{}
	ns := &pb.Stmts{StmtFunction: []*pb.StmtFunction{b, a, b}}
	file := &pb.File{Stmts: &pb.Stmts{StmtFunction: []*pb.StmtFunction{a, b}, StmtNamespace: []*pb.StmtNamespace{{Stmts: ns}}}}
	data, err := marshalTree(file)
	require.NoError(t, err)
	require.Same(t, b, ns.StmtFunction[0])
	var decoded pb.File
	require.True(t, unmarshalTree(data, &decoded))
	list := decoded.Stmts.StmtNamespace[0].Stmts.StmtFunction
	for i, j := range []int{1, 0, 1} {
		require.Same(t, decoded.Stmts.StmtFunction[j], list[i])
	}
	for i := range data {
		require.False(t, unmarshalTree(data[:i], &pb.File{}))
	}
}

func BenchmarkCacheWithoutNamespaces(b *testing.B) {
	file := &pb.File{Stmts: &pb.Stmts{}}
	for range 100 {
		file.Stmts.StmtFunction = append(file.Stmts.StmtFunction, &pb.StmtFunction{})
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := marshalTree(file); err != nil {
			b.Fatal(err)
		}
	}
}
