package command

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// What already broke a rule before the change is debt, not a regression: the
// rules have to be applied to the base as well as to the working tree.
func TestReviewReportsOnlyTheViolationsOfTheChange(t *testing.T) {
	long := func(name string) string {
		return fmt.Sprintf("package src\n\nfunc %s() int {\n%s\treturn 1\n}\n", name, strings.Repeat("\t_ = 1\n", 30))
	}
	dir := t.TempDir()
	inRepository(t, dir, "init", "-q", "-b", "main")
	writeIn(t, dir, "src/old.go", long("Old"))
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "first")
	writeIn(t, dir, "src/recent.go", long("Recent"))

	config := configuration.NewConfiguration()
	require.NoError(t, yaml.Unmarshal([]byte("requirements:\n  rules:\n    volume:\n      max_loc: 20\n"), config))
	require.NotNil(t, config.Requirements)
	require.NoError(t, config.SetSourcesToAnalyzePath([]string{filepath.Join(dir, "src")}))

	var out bytes.Buffer
	cmd := NewReviewCommand(config, bufio.NewWriter(os.Stdout), []engine.Engine{&golang.GolangRunner{}})
	cmd.out = &out
	cmd.BaseRef, cmd.Format = "HEAD", "json"
	require.NoError(t, cmd.Execute())

	var result struct {
		Regressions []struct{ Rule, File string } `json:"regressions"`
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &result))
	var files []string
	for _, regression := range result.Regressions {
		if strings.HasPrefix(regression.Rule, "new-violation:") {
			files = append(files, regression.File)
		}
	}
	assert.Equal(t, []string{"src/recent.go"}, files)

	cmd.FailOn = "hihg"
	assert.ErrorContains(t, cmd.Execute(), "unknown fail-on level")
}
