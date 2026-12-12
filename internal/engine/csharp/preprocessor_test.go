package csharp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func methodsOf(t *testing.T, source string) map[string]int32 {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Source.cs")
	require.NoError(t, os.WriteFile(path, []byte(source), 0o644))
	file, err := CSharpRunner{}.Parse(path)
	require.NoError(t, err)
	lines := map[string]int32{}
	for _, fn := range engine.GetFunctionsInFile(file) {
		lines[fn.GetName().GetShort()] = fn.GetLocation().GetStartLine()
	}
	return lines
}

// A conditional directive may cut a switch or an else-if chain in two. The
// grammar then took the labels and the branches that follow for methods.
func TestAConditionalDirectiveInsideAStatementLosesNoMethod(t *testing.T) {
	source := `class Value
{
    static int Kind(object value)
    {
        if (value == null)
        {
            return 0;
        }
#if HAVE_ADO_NET
        else if (value == DBNull.Value)
        {
            return 1;
        }
#endif
        else if (value is string)
        {
            return 2;
        }
#if HAVE_HALF
        else if (value is Half)
        {
            return 3;
        }
#endif
        return 4;
    }

    bool Assignable(Type type, Type other)
    {
        if (type != null
#if HAVE_DYNAMIC
            && type != typeof(IDynamic)
#endif
            && !type.IsAssignableFrom(other))
        {
            return false;
        }
        return true;
    }

    int Last() { return 1; }
}
`
	assert.Equal(t, map[string]int32{"Kind": 3, "Assignable": 28, "Last": 41}, methodsOf(t, source))
}

func TestDirectivesBetweenMembersAreReadAsTheyStand(t *testing.T) {
	source := `class Value
{
#if NET6
    int A() { return 1; }
#else
    int B() { return 1; }
#endif
    int C() { return 1; }
}
`
	assert.Equal(t, map[string]int32{"A": 4, "B": 6, "C": 8}, methodsOf(t, source))
}
