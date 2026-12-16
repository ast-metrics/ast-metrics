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
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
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

	cmd := NewReviewCommand(config, bufio.NewWriter(os.Stdout), []engine.Engine{&golang.GolangRunner{}})
	cmd.BaseRef, cmd.Format = "HEAD", "json"
	violated := func() (files []string) {
		var out bytes.Buffer
		cmd.out = &out
		require.NoError(t, cmd.Execute())
		var result struct {
			Regressions []struct{ Rule, File string } `json:"regressions"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &result))
		for _, regression := range result.Regressions {
			if strings.HasPrefix(regression.Rule, "new-violation:") {
				files = append(files, regression.File)
			}
		}
		return files
	}
	assert.Equal(t, []string{"src/recent.go"}, violated())

	// the same project, reached through a symbolic link
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err == nil {
		require.NoError(t, config.SetSourcesToAnalyzePath([]string{filepath.Join(link, "src")}))
		cmd.Configuration = config
		assert.Equal(t, []string{"src/recent.go"}, violated())
	}

	cmd.FailOn = "hihg"
	assert.ErrorContains(t, cmd.Execute(), "unknown fail-on level")
}

// A function is judged on what the change wrote of it. Renaming its class or
// moving its file gives it a key the base does not know: it used to read as
// a new complex function, though not one of its lines had changed.
func TestReviewDoesNotBlameAFunctionTheChangeDidNotWrite(t *testing.T) {
	complex := "    public function compute($a, $b, $c)\n    {\n" + strings.Repeat("        if ($a && $b || $c) { return 1; }\n", 6) + "        return 0;\n    }\n"
	simple := "    public function simple()\n    {\n        return 1;\n    }\n"
	class := func(name, body string) string {
		return "<?php\nnamespace App;\n\nclass " + name + "\n{\n" + body + "}\n"
	}
	dir := t.TempDir()
	inRepository(t, dir, "init", "-q", "-b", "main")
	writeIn(t, dir, "src/Billing.php", class("Billing", complex+"\n"+simple))
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "first")

	blamed := func() (subjects []string) {
		t.Helper()
		// the files are listed once per configuration: a new one sees the
		// file that moved
		config := configuration.NewConfiguration()
		require.NoError(t, config.SetSourcesToAnalyzePath([]string{filepath.Join(dir, "src")}))
		var out bytes.Buffer
		cmd := NewReviewCommand(config, &out, []engine.Engine{&php.PhpRunner{}})
		cmd.BaseRef, cmd.Format = "HEAD", "json"
		require.NoError(t, cmd.Execute())
		var result struct {
			Regressions []struct{ Rule, Subject string } `json:"regressions"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &result))
		for _, regression := range result.Regressions {
			if regression.Rule == "new-complex-function" || regression.Rule == "complexity-regression" {
				subjects = append(subjects, regression.Subject)
			}
		}
		return subjects
	}

	// the class renamed, and simple() edited
	writeIn(t, dir, "src/Billing.php", class("Invoicing", complex+"\n"+strings.Replace(simple, "return 1", "return 2", 1)))
	assert.Empty(t, blamed(), "only the line of the class and simple() changed")

	// the file moved, as it was
	writeIn(t, dir, "src/Billing.php", class("Billing", complex+"\n"+simple))
	inRepository(t, dir, "mv", "src/Billing.php", "src/Bill.php")
	assert.Empty(t, blamed(), "a file moved as it was holds no new code")

	// a complex function written for real is still told
	writeIn(t, dir, "src/Bill.php", class("Billing", complex+"\n"+strings.Replace(complex, "compute", "estimate", 1)))
	assert.Equal(t, []string{"Billing::estimate"}, blamed())
}
