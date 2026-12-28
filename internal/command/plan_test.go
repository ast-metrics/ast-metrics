package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanFormats(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "price.ts"), []byte("export function price(n:number){if(n){if(n>5){if(n>6){return n}}}return 0}"), 0644); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	c := PlanCommand{Root: dir, Limit: 3, Format: "json", Explain: true}
	if err := c.Execute(&b); err != nil || !json.Valid(b.Bytes()) {
		t.Fatal(err, b.String())
	}
	c.Format = ""
	c.Output = filepath.Join(dir, "out.md")
	if err := c.Execute(&b); err != nil {
		t.Fatal(err)
	}
	c.Limit = 0
	if c.Execute(&b) == nil {
		t.Fatal("expected invalid limit")
	}
	body, err := os.ReadFile(c.Output)
	if err != nil || !strings.Contains(string(body), "price.ts:1") || !strings.Contains(string(body), "## How priorities work") {
		t.Fatal(err, string(body))
	}
}

func TestPlanReadsAProjectUnderVarFromElsewhere(t *testing.T) {
	tmp := t.TempDir()
	real := filepath.Join(tmp, "real", "www", "app")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "price.ts"), []byte("export function price(n:number){if(n){if(n>5){if(n>6){return n}}}return 0}"), 0644); err != nil {
		t.Fatal(err)
	}
	// Like /var on macOS, a link to /private/var. The default pattern "/var/"
	// excludes a var directory inside a project, not a project under one.
	if err := os.Symlink(filepath.Join(tmp, "real"), filepath.Join(tmp, "var")); err != nil {
		t.Skip(err)
	}
	// Run from elsewhere, on a project under a real var directory, then through
	// the link.
	for _, root := range []string{filepath.Join(tmp, "real", "var", "app"), filepath.Join(tmp, "var", "www", "app")} {
		_ = os.MkdirAll(root, 0o755)
		_ = os.WriteFile(filepath.Join(root, "price.ts"), []byte("export function price(n:number){if(n){if(n>5){if(n>6){return n}}}return 0}"), 0644)
		var b bytes.Buffer
		if err := (PlanCommand{Root: root, Limit: 3, Format: "json"}).Execute(&b); err != nil || !strings.Contains(b.String(), "price.ts") {
			t.Fatal(root, err, b.String())
		}
	}
}
