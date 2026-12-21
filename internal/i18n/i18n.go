// Package i18n provides the small, dependency-free message catalog used by
// every human-readable output of ast-metrics.
//
// A Bundle is immutable once loaded and a Translator is read-only, so reports
// can render their pages in parallel with one translator per run.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/sirupsen/logrus"
)

const (
	// DefaultLanguage is the language used when none is configured, and the
	// fallback for every missing translation.
	DefaultLanguage = "en"

	// ChineseLanguage is the simplified Chinese locale tag.
	ChineseLanguage = "zh-CN"
)

//go:embed locales/*.json
var localeFiles embed.FS

// entry is one message of a catalog. A message is either a plain string or
// an object carrying the plural forms one/other.
type entry struct {
	Text   string
	One    string
	Other  string
	Plural bool
}

// Bundle holds every catalog, loaded once from the embedded locale files.
type Bundle struct {
	entries map[string]map[string]entry
}

var (
	bundleOnce sync.Once
	bundle     *Bundle
)

// DefaultBundle returns the embedded catalog set.
func DefaultBundle() *Bundle {
	bundleOnce.Do(func() {
		loaded, err := loadBundle()
		if err != nil {
			logrus.Warnf("i18n: cannot load embedded catalogs: %v", err)
			loaded = &Bundle{entries: map[string]map[string]entry{}}
		}
		bundle = loaded
	})
	return bundle
}

func loadBundle() (*Bundle, error) {
	files, err := localeFiles.ReadDir("locales")
	if err != nil {
		return nil, err
	}
	out := &Bundle{entries: map[string]map[string]entry{}}
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		tag := strings.TrimSuffix(file.Name(), ".json")
		canonical, ok := Normalize(tag)
		if !ok || canonical != tag {
			continue
		}
		data, err := localeFiles.ReadFile("locales/" + file.Name())
		if err != nil {
			return nil, err
		}
		entries, err := parseCatalog(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Name(), err)
		}
		out.entries[canonical] = entries
	}
	return out, nil
}

func parseCatalog(data []byte) (map[string]entry, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	entries := make(map[string]entry, len(raw))
	for key, value := range raw {
		var text string
		if err := json.Unmarshal(value, &text); err == nil {
			entries[key] = entry{Text: text}
			continue
		}
		var forms struct {
			One   string `json:"one"`
			Other string `json:"other"`
		}
		if err := json.Unmarshal(value, &forms); err != nil {
			return nil, fmt.Errorf("message %q: %w", key, err)
		}
		entries[key] = entry{One: forms.One, Other: forms.Other, Plural: true}
	}
	return entries, nil
}

// Normalize turns a language setting into one of the supported locale tags.
// It reports false when the value is not a known language.
func Normalize(lang string) (string, bool) {
	value := strings.ToLower(strings.TrimSpace(lang))
	value = strings.ReplaceAll(value, "_", "-")
	switch {
	case value == "":
		return DefaultLanguage, true
	case value == "en" || strings.HasPrefix(value, "en-"):
		return DefaultLanguage, true
	case value == "zh" || value == "zh-cn" || value == "zh-hans" || value == "zh-hans-cn" || value == "zh-sg":
		return ChineseLanguage, true
	default:
		return DefaultLanguage, false
	}
}

// Supported lists the locale tags that have an embedded catalog.
func Supported() []string {
	return []string{DefaultLanguage, ChineseLanguage}
}

// Translator renders message keys in one language.
type Translator struct {
	tag     string
	entries map[string]entry
	missing sync.Map
}

// New returns a translator for lang. An unknown or unavailable language falls
// back to English; use Normalize first when the caller wants to warn about it.
func New(lang string) *Translator {
	tag, ok := Normalize(lang)
	if !ok {
		tag = DefaultLanguage
	}
	b := DefaultBundle()
	entries := b.entries[tag]
	if entries == nil {
		tag = DefaultLanguage
		entries = b.entries[DefaultLanguage]
	}
	return &Translator{tag: tag, entries: entries}
}

// Default returns the English translator.
func Default() *Translator { return New(DefaultLanguage) }

// Language returns the canonical locale tag of the translator.
func (t *Translator) Language() string { return t.tag }

// lookup returns the entry for key, falling back to English.
func (t *Translator) lookup(key string) (entry, bool) {
	if t != nil && t.entries != nil {
		if e, ok := t.entries[key]; ok {
			return e, true
		}
	}
	b := DefaultBundle()
	if e, ok := b.entries[DefaultLanguage][key]; ok {
		return e, true
	}
	return entry{}, false
}

// Has reports whether key exists in the current language or in English.
func (t *Translator) Has(key string) bool {
	_, ok := t.lookup(key)
	return ok
}

// warnMissing records a missing key once so a missing translation is visible
// in the logs without flooding them from every rendered row.
func (t *Translator) warnMissing(key string) {
	if t == nil {
		return
	}
	if _, loaded := t.missing.LoadOrStore(key, struct{}{}); !loaded {
		logrus.Warnf("i18n: missing message %q for %s", key, t.tag)
	}
}

var placeholder = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

// interpolate replaces {name} placeholders with values.
func interpolate(template string, params map[string]any) string {
	if len(params) == 0 || !strings.ContainsRune(template, '{') {
		return template
	}
	return placeholder.ReplaceAllStringFunc(template, func(match string) string {
		name := match[1 : len(match)-1]
		value, ok := params[name]
		if !ok {
			return match
		}
		return fmt.Sprint(value)
	})
}

// T returns the message for key with its named placeholders replaced.
func (t *Translator) T(key string, params ...map[string]any) string {
	e, ok := t.lookup(key)
	if !ok {
		t.warnMissing(key)
		return key
	}
	template := e.Text
	if e.Plural {
		template = e.Other
	}
	if len(params) > 0 {
		return interpolate(template, params[0])
	}
	return template
}

// N returns the plural form of key for count n. Chinese uses the "other" form.
func (t *Translator) N(key string, n int, params ...map[string]any) string {
	e, ok := t.lookup(key)
	if !ok {
		t.warnMissing(key)
		return key
	}
	template := e.Text
	if e.Plural {
		if t.languageBase() == "en" && n == 1 {
			template = e.One
		} else {
			template = e.Other
		}
	}
	merged := map[string]any{"n": n}
	if len(params) > 0 {
		for k, v := range params[0] {
			merged[k] = v
		}
	}
	return interpolate(template, merged)
}

func (t *Translator) languageBase() string {
	if t == nil {
		return DefaultLanguage
	}
	if idx := strings.IndexByte(t.tag, '-'); idx > 0 {
		return t.tag[:idx]
	}
	return t.tag
}

// List joins items the way the language does.
func (t *Translator) List(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		if t.languageBase() == "zh" {
			return items[0] + "和" + items[1]
		}
		return items[0] + " and " + items[1]
	default:
		if t.languageBase() == "zh" {
			return strings.Join(items, "、")
		}
		return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
	}
}

// Export returns the message templates whose keys start with one of prefixes
// (all messages when no prefix is given), for injection into browser scripts.
// Plural messages export their "other" form.
func (t *Translator) Export(prefixes ...string) map[string]string {
	include := func(key string) bool {
		if len(prefixes) == 0 {
			return true
		}
		for _, prefix := range prefixes {
			if strings.HasPrefix(key, prefix) {
				return true
			}
		}
		return false
	}
	// Current language first, English fills the gaps.
	out := map[string]string{}
	b := DefaultBundle()
	keys := map[string]bool{}
	for _, source := range []map[string]entry{b.entries[DefaultLanguage], t.entries} {
		for key := range source {
			if include(key) {
				keys[key] = true
			}
		}
	}
	sorted := make([]string, 0, len(keys))
	for key := range keys {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)
	for _, key := range sorted {
		e, ok := t.lookup(key)
		if !ok {
			continue
		}
		if e.Plural {
			out[key] = e.Other
		} else {
			out[key] = e.Text
		}
	}
	return out
}

// ExportJSON returns Export encoded as JSON with angle brackets escaped, safe
// to embed in a <script> element.
func (t *Translator) ExportJSON(prefixes ...string) string {
	data, err := json.Marshal(t.Export(prefixes...))
	if err != nil {
		return "{}"
	}
	out := strings.ReplaceAll(string(data), "<", `\u003c`)
	out = strings.ReplaceAll(out, ">", `\u003e`)
	out = strings.ReplaceAll(out, "&", `\u0026`)
	return out
}
