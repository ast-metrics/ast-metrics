package configuration

import (
	"github.com/sirupsen/logrus"

	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

// NormalizeLanguage canonicalizes the configured report language. An empty
// value leaves the default (English) in place; an unsupported value falls back
// to English with a warning instead of failing an analysis.
func (c *Configuration) NormalizeLanguage() {
	if c == nil {
		return
	}
	if c.Language == "" {
		c.Language = i18n.DefaultLanguage
		return
	}
	tag, ok := i18n.Normalize(c.Language)
	if !ok {
		logrus.Warnf("unsupported language %q, falling back to %s (supported: %v)", c.Language, i18n.DefaultLanguage, i18n.Supported())
		c.Language = i18n.DefaultLanguage
		return
	}
	c.Language = tag
}
