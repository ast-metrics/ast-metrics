package architecture

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestImpactGoSignatureEquivalence(t *testing.T) {
	for _, test := range []struct {
		before, after string
		changed       bool
	}{
		{"func F(a int,b int) (c int)", "func F(x,y int) int", false},
		{"func F(a int,b int)", "func F(a int)", true},
		{"func F(callback func(name string))", "func F(func(string))", false},
		{"type F interface{ Read(x int); Close() }", "type F interface{ Close(); Read(int) }", false},
		{"type F interface{ Read() }", "type F interface{ Read(); Close() }", true},
		{"func F(a ...int)", "func F(a []int)", true},
		{"func (v *T) F()", "func (v T) F()", true},
	} {
		before, after := declarations{}, declarations{}
		require.True(t, before.read("a.go", []byte("package p\n"+test.before)))
		require.True(t, after.read("b.go", []byte("package p\n"+test.after)))
		result := Impact{Base: "abc"}
		result.compareExports(before, after, nil)
		require.Equal(t, test.changed, len(result.GoExports) > 0, "%s vs %s", test.before, test.after)
	}
}

func TestImpactGoAmbiguousBuildVariants(t *testing.T) {
	ds := declarations{}
	require.True(t, ds.read("read_linux.go", []byte("package files\nfunc Read() int")))
	require.False(t, ds.read("read_windows.go", []byte("package files\nfunc Read() string")))
}
