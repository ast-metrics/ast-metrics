package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		assert.Contains(t, report, "HIGH", "a new cycle blocks --fail-on high")
		assert.NotContains(t, summary, "➖")
	}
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
