package architecture

import (
	"os/exec"
	"reflect"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

func TestInstructionsThatNameAPathThatIsGoneAreStale(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	write(t, root, "app/Billing/Invoice.php", "<?php\n")
	write(t, root, "docs/guide.md", "guide\n")
	write(t, root, ".gitignore", "/app/cache/\n")
	write(t, root, "CLAUDE.md", "# Rules\n\n"+
		"Invoices live in `app/Billing/Invoice.php`, see `app/Billing/Invoice.php:12` and `app/Billing.Compute`.\n"+ // there, and a symbol
		"Payments live in `app/Payment/Gateway.php` and in `app/Billing/`.\n"+ // gone, line 4
		"Run `vendor/bin/phpunit tests/Unit` and `npm run build`, read `https://example.org/a/b`.\n"+ // commands
		"Use `App\\Billing\\Invoice`, never `src/**/*.ts` nor `app/cache/routes.php`.\n"+ // a class, a pattern, ignored
		"```\napp/Old/Thing.php\n`app/Old/Other.php`\n```\n"+ // an example
		"Read `docs/guide.md` and `docs/missing.md`.\n") // gone, line 11
	write(t, root, "app/AGENTS.md", "Start from `Billing/Invoice.php`, not from `Billing/Gone.php`.\n")
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %s", out)
	}
	r, err := repo.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Stale{
		{File: "CLAUDE.md", Line: 4, Path: "app/Payment/Gateway.php"},
		{File: "CLAUDE.md", Line: 11, Path: "docs/missing.md"},
		{File: "app/AGENTS.md", Line: 1, Path: "Billing/Gone.php"},
	}
	if got := Instructions(r); !reflect.DeepEqual(got, want) {
		t.Errorf("stale = %+v, want %+v", got, want)
	}
}
