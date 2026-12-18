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

func TestReviewSummarizesNewCycle(t *testing.T) {
	dir := t.TempDir()
	inRepository(t, dir, "init", "-q", "-b", "main")
	writeIn(t, dir, "go.mod", "module example.com/shop\n")
	writeIn(t, dir, "orders/create.go", "package orders\nimport \"example.com/shop/payment\"\nfunc Create(){ payment.Pay() }\n")
	writeIn(t, dir, "payment/pay.go", "package payment\nfunc Pay() {}\n")
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "base")
	writeIn(t, dir, "payment/pay.go", "package payment\nimport \"example.com/shop/orders\"\nfunc Pay(){ orders.Create() }\n")
	config := configuration.NewConfiguration()
	require.NoError(t, config.SetSourcesToAnalyzePath([]string{dir}))
	var out bytes.Buffer
	cmd := NewReviewCommand(config, &out, []engine.Engine{&golang.GolangRunner{}})
	cmd.BaseRef, cmd.FailOn = "HEAD", "any"
	cmd.ReportMarkdown = filepath.Join(t.TempDir(), "review.md")
	require.ErrorContains(t, cmd.Execute(), "quality gate failed")
	md, err := os.ReadFile(cmd.ReportMarkdown)
	require.NoError(t, err)
	for _, report := range []string{out.String(), string(md)} {
		summary, _, found := strings.Cut(report, "Regressions")
		require.True(t, found)
		assert.Contains(t, summary, "New dependency cycle: payment → orders → payment")
		assert.NotContains(t, summary, "➖")
	}
}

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

// The review says where the change lands among the communities: a module it
// makes depend on another for the first time, and two modules it touches
// together that the history of the year never touched together. The commits
// of the branch are the change itself, not its history.
func TestReviewToldWhereTheChangeLandsAmongTheCommunities(t *testing.T) {
	module := func(namespace string, extra map[string]string) map[string]string {
		uses := map[string][]string{"A": {"B", "C"}, "B": {"C", "D"}, "C": {"D"}, "D": {}}
		files := map[string]string{}
		for _, name := range []string{"A", "B", "C", "D"} {
			source := "<?php\nnamespace App\\" + namespace + ";\n\n"
			params := []string{}
			for i, used := range uses[name] {
				source += "use App\\" + namespace + "\\" + used + ";\n"
				params = append(params, fmt.Sprintf("%s $p%d", used, i))
			}
			if other, ok := extra[name]; ok {
				source += "use " + other + ";\n"
				params = append(params, other[strings.LastIndex(other, "\\")+1:]+" $other")
			}
			source += "\nfinal class " + name + "\n{\n    public function __construct(" + strings.Join(params, ", ") + ") {}\n}\n"
			files["src/"+namespace+"/"+name+".php"] = source
		}
		return files
	}
	dir := t.TempDir()
	write := func(files map[string]string) {
		for path, source := range files {
			writeIn(t, dir, path, source)
		}
	}
	inRepository(t, dir, "init", "-q", "-b", "main")
	// Both modules are written, then worked on, never together.
	for _, namespace := range []string{"Billing", "Shipping"} {
		write(module(namespace, nil))
		inRepository(t, dir, "add", "-A")
		inRepository(t, dir, "commit", "-qm", namespace)
	}
	for i := 0; i < 10; i++ {
		for _, namespace := range []string{"Billing", "Shipping"} {
			for _, name := range []string{"A", "B"} {
				path := filepath.Join(dir, "src", namespace, name+".php")
				f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
				require.NoError(t, err)
				fmt.Fprintf(f, "// %d\n", i)
				require.NoError(t, f.Close())
			}
			inRepository(t, dir, "commit", "-qam", fmt.Sprintf("%s %d", namespace, i))
		}
	}
	// The branch touches them together, again and again.
	inRepository(t, dir, "checkout", "-qb", "feature")
	for i := 0; i < 6; i++ {
		for _, path := range []string{"src/Billing/C.php", "src/Shipping/C.php"} {
			f, err := os.OpenFile(filepath.Join(dir, path), os.O_APPEND|os.O_WRONLY, 0)
			require.NoError(t, err)
			fmt.Fprintf(f, "// branch %d\n", i)
			require.NoError(t, f.Close())
		}
		inRepository(t, dir, "commit", "-qam", fmt.Sprintf("together %d", i))
	}
	// And Billing starts using Shipping.
	write(map[string]string{"src/Billing/A.php": module("Billing", map[string]string{"A": `App\Shipping\D`})["src/Billing/A.php"]})

	config := configuration.NewConfiguration()
	require.NoError(t, config.SetSourcesToAnalyzePath([]string{filepath.Join(dir, "src")}))
	var out bytes.Buffer
	cmd := NewReviewCommand(config, &out, []engine.Engine{&php.PhpRunner{}})
	cmd.BaseRef, cmd.Format = "main", "json"
	require.NoError(t, cmd.Execute())
	var result struct {
		Regressions []struct{ Rule, File, Message string } `json:"regressions"`
		Footprint   struct {
			Touched []struct{ Name string } `json:"touched"`
			Pairs   int                     `json:"pairs"`
		} `json:"footprint"`
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &result), out.String())
	told := map[string]string{}
	for _, regression := range result.Regressions {
		if strings.HasPrefix(regression.Rule, "community.") {
			told[regression.Rule] = regression.File + ": " + regression.Message
		}
	}
	assert.Equal(t, "src/Billing/A.php: Billing now depends on Shipping, which it did not use before: A uses D.", told["community.crossing"])
	assert.Equal(t, "src/Billing/A.php: The change touches Billing and Shipping together, which no commit did this year (11 and 11 commits touched each).", told["community.unprecedented"])
	assert.Len(t, result.Footprint.Touched, 2)
}

func TestReviewIncompleteParse(t *testing.T) {
	dir := t.TempDir()
	inRepository(t, dir, "init", "-q", "-b", "main")
	const valid = "package payment\nfunc Pay() {}\n"
	const broken = "package payment\nfunc Pay( {\n"
	writeIn(t, dir, "payment/pay.go", valid)
	writeIn(t, dir, "payment/legacy.go", broken)
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "base")

	run := func(failOn string) (string, error) {
		t.Helper()
		config := configuration.NewConfiguration()
		require.NoError(t, config.SetSourcesToAnalyzePath([]string{dir}))
		var out bytes.Buffer
		cmd := NewReviewCommand(config, &out, []engine.Engine{&golang.GolangRunner{}})
		cmd.BaseRef, cmd.Format, cmd.FailOn = "HEAD", "json", failOn
		err := cmd.Execute()
		return out.String(), err
	}
	writeIn(t, dir, "payment/pay.go", broken)
	out, err := run("any")
	assert.ErrorContains(t, err, "incomplete")
	var result struct {
		Gate        string
		ParseErrors []string
	}
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	assert.Equal(t, "incomplete", result.Gate)
	assert.Equal(t, []string{"payment/pay.go"}, result.ParseErrors)

	out, err = run("never")
	require.NoError(t, err)
	assert.Contains(t, out, `"gate": "incomplete"`)

	writeIn(t, dir, "payment/pay.go", valid+"// repaired\n")
	out, err = run("any")
	require.NoError(t, err)
	assert.Contains(t, out, `"gate": "passed"`)
	assert.NotContains(t, out, "parseErrors")
}
