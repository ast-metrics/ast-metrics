package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/ast-metrics/ast-metrics/internal/review"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

type countedGoRunner struct {
	golang.GolangRunner
	dumps int
}

func (r *countedGoRunner) DumpAST() []*pb.File {
	r.dumps++
	return r.GolangRunner.DumpAST()
}

func TestCleanReviewWritesReportsWithoutParsing(t *testing.T) {
	root, output := t.TempDir(), t.TempDir()
	inRepository(t, root, "init", "-q", "-b", "main")
	writeIn(t, root, "f.go", "package p\n")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "base")
	config := configuration.NewConfiguration()
	require.NoError(t, config.SetSourcesToAnalyzePath([]string{root}))
	runner := &countedGoRunner{}
	var out bytes.Buffer
	cmd := NewReviewCommand(config, &out, []engine.Engine{runner})
	cmd.BaseRef, cmd.Format, cmd.FailOn = "HEAD", "json", "any"
	cmd.ReportJson = filepath.Join(output, "review.json")
	cmd.ReportMarkdown = filepath.Join(output, "review.md")
	cmd.ReportSarif = filepath.Join(output, "review.sarif")
	require.NoError(t, cmd.Execute())
	require.Zero(t, runner.dumps)
	var result review.Result
	require.NoError(t, json.Unmarshal(out.Bytes(), &result))
	require.Equal(t, "passed", result.Gate)
	require.NotEmpty(t, result.HeadSha)
	require.Equal(t, result.HeadSha, result.BaseSha)
	require.NotNil(t, result.Regressions)
	require.Empty(t, result.Regressions)
	report, err := os.ReadFile(cmd.ReportJson)
	require.NoError(t, err)
	require.JSONEq(t, out.String(), string(report))
	require.FileExists(t, cmd.ReportMarkdown)
	require.FileExists(t, cmd.ReportSarif)
	out.Reset()
	writeIn(t, root, "added.go", "package p\nfunc Added() {}\n")
	require.NoError(t, cmd.Execute())
	require.Positive(t, runner.dumps)
	require.NoError(t, json.Unmarshal(out.Bytes(), &result))
	require.Equal(t, 1, result.Summary.FilesAdded)
}
