package configuration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

func TestNormalizeLanguage(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", i18n.DefaultLanguage},
		{"zh-CN", i18n.ChineseLanguage},
		{"zh_CN", i18n.ChineseLanguage},
		{"zh-Hans", i18n.ChineseLanguage},
		{"en-US", i18n.DefaultLanguage},
		{"fr", i18n.DefaultLanguage},
	}
	for _, tc := range cases {
		cfg := &Configuration{Language: tc.in}
		cfg.NormalizeLanguage()
		if cfg.Language != tc.want {
			t.Errorf("NormalizeLanguage(%q) = %q, want %q", tc.in, cfg.Language, tc.want)
		}
	}
}

func TestLoadLanguageFromConfigurationFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ast-metrics.yaml")
	if err := os.WriteFile(path, []byte("language: zh-CN\nsources:\n  - ./\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := (&ConfigurationLoader{FilenameToChecks: []string{path}}).Loads(NewConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Language != "zh-CN" {
		t.Fatalf("language = %q, want zh-CN", cfg.Language)
	}
	if got := cfg.Translator().Language(); got != i18n.ChineseLanguage {
		t.Fatalf("translator language = %q", got)
	}
}

func TestScopeOnlyClearsLanguage(t *testing.T) {
	cfg := &Configuration{Language: "zh-CN", SourcesToAnalyzePath: []string{"."}}
	cfg.scopeOnly()
	if cfg.Language != "" {
		t.Errorf("language should be cleared on scope config, got %q", cfg.Language)
	}
}
