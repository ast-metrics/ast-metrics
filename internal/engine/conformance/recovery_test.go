package conformance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/stretchr/testify/require"
)

func TestParserReportsAndClearsSyntaxErrors(t *testing.T) {
	for _, tc := range parserInputs {
		t.Run(tc.lang, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.filename)
			runner := runnerFor(tc.lang)
			runner.SetConfiguration(configuration.NewConfiguration())
			check := func(src string, broken bool) {
				t.Helper()
				require.NoError(t, os.WriteFile(path, []byte(src), 0600))
				file, err := runner.Parse(path)
				require.NoError(t, err)
				require.NotNil(t, file.Stmts)
				if broken {
					require.Equal(t, []string{"Parse error"}, file.Errors)
				} else {
					require.Empty(t, file.Errors, "valid input: %s", src)
				}
			}
			check(tc.broken, true)
			for _, sc := range scenarios {
				if src, ok := sc.impl[tc.lang]; ok {
					check(src, false)
				}
			}
		})
	}
}
