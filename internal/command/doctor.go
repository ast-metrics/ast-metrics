package command

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
)

// Doctor keeps the default check cheap. Parsing the repository is opt-in.
func Doctor(out io.Writer, config string, imports bool) error {
	cfg, err := projectSettings(config)
	if err != nil {
		return err
	}
	r, err := repo.Open(".")
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Project  %s\n", r.Root)
	describeGit(&b, r)
	err = describeSettings(&b, cfg)
	fmt.Fprintln(&b, "\nCoverage  "+coverageFiles())
	describeReport(&b, cfg, config)
	if imports && err == nil {
		err = describeImports(&b, r)
	} else if err == nil {
		b.WriteString("\nTo check dependencies, run ast-metrics doctor --imports.\n")
	}
	if _, writeErr := io.WriteString(out, b.String()); writeErr != nil {
		return writeErr
	}
	return err
}

func describeGit(b *strings.Builder, r *repo.Repo) {
	if _, err := exec.LookPath("git"); err != nil {
		b.WriteString("Git  Not installed or missing from PATH. Install Git to use review.\n")
		return
	}
	if !r.Git {
		b.WriteString("Git  No repository found. You can still run ast-metrics analyze .\n")
		return
	}
	head, err := r.Resolve("HEAD")
	if err != nil {
		b.WriteString("Git  No commit found. Create the first commit before running review.\n")
		return
	}
	fmt.Fprintf(b, "Git  HEAD %s", head[:min(8, len(head))])
	for _, ref := range defaultBaseRefs {
		if _, err := r.Resolve(ref); err == nil {
			fmt.Fprintf(b, " · review compares with %s by default\n", ref)
			return
		}
	}
	b.WriteString(" · no default base found. Use ast-metrics review --base HEAD for local edits.\n")
}

func describeSettings(b *strings.Builder, cfg *configuration.Configuration) error {
	name := cfg.ConfigurationFilePath
	if name == "" {
		name = "Built-in defaults"
	}
	fmt.Fprintf(b, "\nSettings  %s\n", name)
	sources := cfg.SourcesToAnalyzePath
	if len(sources) == 0 {
		sources = []string{"."}
	}
	fmt.Fprintf(b, "Sources  %s\n", strings.Join(sources, ", "))
	fmt.Fprintf(b, "Exclusions  %s\n", strings.Join(cfg.ExcludePatterns, ", "))
	for _, pattern := range cfg.ExcludePatterns {
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("invalid exclusion %q: %w", pattern, err)
		}
	}
	if err := cfg.SetSourcesToAnalyzePath(sources); err != nil {
		return fmt.Errorf("check the sources in %s: %w", name, err)
	}
	return nil
}

// These conventional names are hints only. A file can be stale or empty.
func coverageFiles() string {
	var found []string
	for _, path := range []string{"coverage.out", "cover.out", "coverage.xml", "clover.xml", "lcov.info", "coverage/lcov.info", "coverage/coverage-final.json", "build/reports/jacoco/test/jacocoTestReport.xml"} {
		if info, err := os.Stat(filepath.FromSlash(path)); err == nil && info.Mode().IsRegular() {
			found = append(found, path)
		}
	}
	if len(found) == 0 {
		return "No common coverage files found in the current directory."
	}
	return strings.Join(found, ", ") + " (files found, coverage not verified)"
}

func describeReport(b *strings.Builder, cfg *configuration.Configuration, config string) {
	index, err := existingIndex(reportDir(cfg))
	if err == nil {
		fmt.Fprintf(b, "HTML report  %s\n", index)
		if config == "" {
			b.WriteString("  Open it with ast-metrics open.\n")
		} else {
			b.WriteString("  Run ast-metrics open with the same --config option.\n")
		}
		return
	}
	fmt.Fprintf(b, "HTML report  Not available in %q.\n", reportDir(cfg))
	switch {
	case cfg.Reports.Html == "":
		b.WriteString("  Run ast-metrics analyze --report-html ast-metrics-html-report.\n")
	case config != "":
		b.WriteString("  Run ast-metrics analyze with the same --config option.\n")
	default:
		b.WriteString("  Run ast-metrics analyze to generate it.\n")
	}
}
