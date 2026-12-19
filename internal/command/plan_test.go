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
