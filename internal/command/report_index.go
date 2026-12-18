package command

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
)

func projectSettings(path string) (*configuration.Configuration, error) {
	loader := configuration.NewConfigurationLoader()
	if path != "" {
		loader.FilenameToChecks = []string{path}
	}
	cfg, err := loader.Loads(configuration.NewConfiguration())
	if err != nil {
		return nil, fmt.Errorf("cannot load project settings: %w", err)
	}
	if path != "" && !cfg.IsComingFromConfigFile {
		return nil, fmt.Errorf("cannot read --config %q. Check the file path and permissions", path)
	}
	return cfg, nil
}

func reportDir(cfg *configuration.Configuration) string {
	if cfg.Reports.Html != "" {
		return cfg.Reports.Html
	}
	return "ast-metrics-html-report"
}

// ReportIndex resolves an explicit path independently of the current
// project's settings. This also lets a reader open another project's report.
func ReportIndex(path, config string) (string, error) {
	if path == "" {
		cfg, err := projectSettings(config)
		if err != nil {
			return "", err
		}
		path = reportDir(cfg)
	} else if config != "" {
		return "", fmt.Errorf("choose either a report path or --config")
	}
	return existingIndex(path)
}

func existingIndex(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		path = filepath.Join(path, "index.html")
		info, err = os.Stat(path)
	}
	if os.IsNotExist(err) {
		return "", fmt.Errorf("no HTML report at %q. Run ast-metrics analyze --report-html ast-metrics-html-report, then ast-metrics open ast-metrics-html-report", path)
	}
	if err != nil {
		return "", err
	}
	if filepath.Base(path) != "index.html" || !info.Mode().IsRegular() {
		return "", fmt.Errorf("expected a report directory or index.html, got %q", path)
	}
	return path, nil
}
