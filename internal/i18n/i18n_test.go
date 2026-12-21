package i18n

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := map[string]struct {
		tag string
		ok  bool
	}{
		"":             {DefaultLanguage, true},
		"en":           {DefaultLanguage, true},
		"en-US":        {DefaultLanguage, true},
		"zh":           {ChineseLanguage, true},
		"zh-CN":        {ChineseLanguage, true},
		"zh_CN":        {ChineseLanguage, true},
		"zh-Hans":      {ChineseLanguage, true},
		"zh-Hans-CN":   {ChineseLanguage, true},
		"zh-SG":        {ChineseLanguage, true},
		"fr":           {DefaultLanguage, false},
		"not-a-locale": {DefaultLanguage, false},
	}
	for input, want := range cases {
		tag, ok := Normalize(input)
		if tag != want.tag || ok != want.ok {
			t.Errorf("Normalize(%q) = (%q, %v), want (%q, %v)", input, tag, ok, want.tag, want.ok)
		}
	}
}

func TestTranslatorFallsBackToEnglish(t *testing.T) {
	tr := New("fr")
	if tr.Language() != DefaultLanguage {
		t.Fatalf("language = %q, want %s", tr.Language(), DefaultLanguage)
	}
	if got := tr.T("report.summary.section.size"); got != "Size" {
		t.Errorf("fallback = %q, want Size", got)
	}
}

func TestPluralEnglishAndChinese(t *testing.T) {
	en := New("en")
	if got := en.N("report.summary.hotspots_title", 1, map[string]any{"shown": 5, "threshold": "0.70"}); got != "Hotspots (top 5, 1 file scoring 0.70 or more)" {
		t.Errorf("en singular = %q", got)
	}
	if got := en.N("report.summary.hotspots_title", 2, map[string]any{"shown": 5, "threshold": "0.70"}); got != "Hotspots (top 5, 2 files scoring 0.70 or more)" {
		t.Errorf("en plural = %q", got)
	}
	zh := New("zh-CN")
	got := zh.N("report.summary.hotspots_title", 1, map[string]any{"shown": 5, "threshold": "0.70"})
	if !strings.Contains(got, "重点治理区域") || !strings.Contains(got, "1 个文件") {
		t.Errorf("zh = %q", got)
	}
}

func TestPlaceholderInterpolation(t *testing.T) {
	tr := New("zh-CN")
	got := tr.T("report.summary.classes_below_value", map[string]any{"below": 2, "total": 5})
	if got != "已测量 5 个中的 2 个" {
		t.Errorf("got %q", got)
	}
	// Unknown placeholders stay untouched so the missing value is easy to spot.
	got = tr.T("report.summary.classes_below_value", map[string]any{"below": 2})
	if !strings.Contains(got, "{total}") {
		t.Errorf("expected {total} placeholder, got %q", got)
	}
}

func TestMissingKeyReturnsKey(t *testing.T) {
	tr := New("en")
	if got := tr.T("no.such.key"); got != "no.such.key" {
		t.Errorf("got %q", got)
	}
}

func TestList(t *testing.T) {
	items := []string{"A", "B", "C"}
	if got := New("en").List(items); got != "A, B, and C" {
		t.Errorf("en list = %q", got)
	}
	if got := New("zh-CN").List(items); got != "A、B、C" {
		t.Errorf("zh list = %q", got)
	}
	if got := New("zh-CN").List(items[:2]); got != "A和B" {
		t.Errorf("zh pair = %q", got)
	}
}

type rawEntry = json.RawMessage

func readCatalog(t *testing.T, path string) map[string]rawEntry {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]rawEntry
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return out
}

var testPlaceholder = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

func placeholders(raw rawEntry) map[string]bool {
	out := map[string]bool{}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		var forms map[string]string
		if err := json.Unmarshal(raw, &forms); err != nil {
			return out
		}
		for _, value := range forms {
			for _, m := range testPlaceholder.FindAllStringSubmatch(value, -1) {
				out[m[1]] = true
			}
		}
		return out
	}
	for _, m := range testPlaceholder.FindAllStringSubmatch(text, -1) {
		out[m[1]] = true
	}
	return out
}

func rawText(raw rawEntry) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var forms map[string]string
	_ = json.Unmarshal(raw, &forms)
	if other, ok := forms["other"]; ok {
		return other
	}
	return forms["one"]
}

func TestCatalogParityAndPlaceholders(t *testing.T) {
	en := readCatalog(t, filepath.Join("locales", "en.json"))
	zh := readCatalog(t, filepath.Join("locales", "zh-CN.json"))
	if len(en) != len(zh) {
		t.Errorf("catalog size differs: en=%d zh=%d", len(en), len(zh))
	}
	for key, enRaw := range en {
		zhRaw, ok := zh[key]
		if !ok {
			t.Errorf("missing zh-CN key %q", key)
			continue
		}
		if strings.TrimSpace(rawText(enRaw)) == "" || strings.TrimSpace(rawText(zhRaw)) == "" {
			t.Errorf("empty translation for %q", key)
		}
		enPh, zhPh := placeholders(enRaw), placeholders(zhRaw)
		for name := range enPh {
			if !zhPh[name] {
				t.Errorf("%q: zh-CN misses placeholder {%s}", key, name)
			}
		}
		for name := range zhPh {
			if !enPh[name] {
				t.Errorf("%q: en misses placeholder {%s}", key, name)
			}
		}
	}
	for key := range zh {
		if _, ok := en[key]; !ok {
			t.Errorf("zh-CN key %q missing from en.json", key)
		}
	}
}

func TestTemplateMessageKeysExist(t *testing.T) {
	bundle := DefaultBundle()
	enKeys := bundle.entries[DefaultLanguage]
	root := filepath.Join("..", "report", "templates")
	trRe := regexp.MustCompile(`\btr\("([^"]+)"`)
	jsRe := regexp.MustCompile(`\bt\('([^']+)'`)
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".html") && !strings.HasSuffix(path, ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, re := range []*regexp.Regexp{trRe, jsRe} {
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				if _, ok := enKeys[m[1]]; !ok {
					t.Errorf("%s uses missing message key %q", path, m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
