package conformance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestCachedMetricsMatchFreshAnalysis(t *testing.T) {
	for _, lang := range allLanguages {
		t.Run(lang, func(t *testing.T) {
			root, cache := t.TempDir(), t.TempDir()
			path := filepath.Join(root, "sample."+lang)
			run := func(dir string) *pb.File {
				r := runnerFor(lang)
				r.SetConfiguration(&configuration.Configuration{ReviewCacheDir: dir})
				file, err := r.Parse(path)
				require.NoError(t, err)
				analyzer.AnalyzeFile(file)
				file.Checksum = ""
				return file
			}
			for _, scenario := range llocScenarios {
				source, ok := scenario.impl[lang]
				if !ok {
					continue
				}
				require.NoError(t, os.WriteFile(path, []byte(source), 0600))
				want := run("")
				require.True(t, proto.Equal(want, run(cache)), "cold %s", scenario.name)
				require.True(t, proto.Equal(want, run(cache)), "warm %s", scenario.name)
			}
			entries, err := os.ReadDir(cache)
			require.NoError(t, err)
			require.NotEmpty(t, entries)
		})
	}
}

func TestCacheUsesCurrentModuleAndTestPath(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	parse := func(lang, name, src string) *pb.File {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
		require.NoError(t, os.WriteFile(path, []byte(src), 0600))
		r := runnerFor(lang)
		r.SetConfiguration(&configuration.Configuration{ReviewCacheDir: cache})
		file, err := r.Parse(path)
		require.NoError(t, err)
		return file
	}
	for _, mod := range []string{"before", "after"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+mod+"\n"), 0600))
		f := parse(langGo, "pkg/x.go", "package pkg\n")
		require.Equal(t, mod+"/pkg", f.Stmts.StmtNamespace[0].Name.Qualified)
	}
	require.False(t, parse(langJava, "src/main/X.java", "class X {}").IsTest)
	require.True(t, parse(langJava, "src/test/X.java", "class X {}").IsTest)
}
