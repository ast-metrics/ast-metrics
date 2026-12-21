package architecture

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAMonorepoProjectReadsFromItsOwnDirectory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("AST_METRICS_ARCHITECTURE_CACHE", "off")
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(string(out))
		}
		return strings.TrimSpace(string(out))
	}
	for _, project := range []string{"services/shop", "services/blog"} {
		write(t, root, project+"/go.mod", "module example.com/"+filepath.Base(project)+"\n\ngo 1.22\n")
		write(t, root, project+"/core/money.go", "package core\n\nfunc Zero() int { return 0 }\n")
		write(t, root, project+"/cart/cart.go", "package cart\n\nfunc Total() int { return 1 }\n")
		write(t, root, project+"/cart/tax/tax.go", "package tax\n\nfunc Rate() int { return 0 }\n")
	}
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-qm", "start")
	base := git("rev-parse", "HEAD")
	for _, name := range []string{"shop", "blog"} {
		write(t, root, "services/"+name+"/cart/cart.go", "package cart\n\nimport (\n\t\"example.com/"+name+"/cart/tax\"\n\t\"example.com/"+name+"/core\"\n)\n\nfunc Total() int { return core.Zero() + tax.Rate() }\n")
	}
	git("commit", "-qam", "cart uses money")

	change, err := CheckBetween(filepath.Join(root, "services", "shop"), base, "HEAD", true)
	if err != nil {
		t.Fatal(err)
	}
	if change.Scope != "services/shop" || len(change.Facts) != 1 {
		t.Fatalf("scope %q, facts %+v", change.Scope, change.Facts)
	}
	f := change.Facts[0]
	if f.From != "cart" || f.To != "core" || f.Samples[0][0] != "cart/cart.go" {
		t.Fatalf("names are not read from the project: %+v", f)
	}
	if got := change.headline(); got != "1 new dependency" {
		t.Errorf("headline = %q", got)
	}
	for _, row := range change.Scores.Rows {
		if strings.Contains(row.File, "blog") || strings.HasPrefix(row.File, "services/") {
			t.Errorf("complexity row %q", row.File)
		}
	}
	if change.BaseName() != "" || change.TargetName() != "HEAD" {
		t.Errorf("base %q, target %q", change.BaseName(), change.TargetName())
	}
	var html strings.Builder
	if err := change.WriteHTML(&html); err != nil || strings.Contains(html.String(), base) && strings.Contains(html.String(), "</svg>"+base) {
		t.Fatal("the base commit is spelled twice", err)
	}
}
