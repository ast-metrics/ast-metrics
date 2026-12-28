package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnUncommittedImportThatClosesACycleIsTold(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("AST_METRICS_ARCHITECTURE_CACHE", "off")
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	write(t, root, "shop/cart.py", "from core import money\n\ndef total():\n    return money.zero()\n")
	write(t, root, "core/money.py", "def zero():\n    return 0\n")
	write(t, root, "core/__init__.py", "")
	write(t, root, "shop/__init__.py", "")
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "first")

	clean, err := Check(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if clean.Broke() || len(clean.Facts) != 0 {
		t.Fatalf("nothing changed, got %+v", clean)
	}

	// core starts importing shop, which is built on it.
	write(t, root, "core/money.py", "from shop import cart\n\ndef zero():\n    return cart.total() * 0\n")
	change, err := Check(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if change.Cycles != 1 || !change.Broke() || change.Before != 0 || change.After != 1 {
		t.Fatalf("change = %+v", change)
	}
	if text := change.Text(); !strings.Contains(text, "core now imports shop, which already depends on it: a cycle") {
		t.Errorf("text = %s", text)
	}
	git("commit", "-am", "introduce cycle")
	git("tag", "cycle")
	write(t, root, "core/money.py", "def zero():\n    return 0\n")
	git("commit", "-am", "remove cycle")
	write(t, root, "core/money.py", "from shop import cart\n\ndef zero():\n    return cart.total() * 0\n")
	write(t, root, "other/local.py", "from core import money\n")
	fixed, err := CheckBetween(root, "cycle", "HEAD", true)
	if err != nil {
		t.Fatal(err)
	}
	if fixed.Broke() || fixed.Before != 1 || fixed.After != 0 || fixed.TargetSHA == "" || fixed.Watch == nil || fixed.Scores == nil || strings.Contains(fixed.Markdown(), "working tree") {
		t.Fatalf("%+v", fixed)
	}
	var html strings.Builder
	if err := fixed.WriteHTML(&html); err != nil || !strings.Contains(html.String(), "</svg>HEAD<small>") || strings.Contains(html.String(), "other/local.py") {
		t.Fatal("incorrect target", err)
	}
	introduced, err := CheckBetween(root, "HEAD~2", "cycle", false)
	if err != nil || introduced.Cycles != 1 || !introduced.Broke() {
		t.Fatal(introduced, err)
	}
	if _, err := CheckBetween(root, "cycle", "missing-branch", false); err == nil {
		t.Fatal("unknown target")
	}
	git("commit", "--allow-empty", "-m", "unrelated")
	replay, err := CheckBetween(root, "cycle", "HEAD", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := replay.Trace(root); err != nil {
		t.Fatal(err)
	}
	if len(replay.Facts) == 0 || replay.Facts[0].Commit != fixed.TargetSHA || !strings.Contains(replay.Markdown(), fixed.TargetSHA[:12]) {
		t.Fatalf("wrong commit: %+v", replay.Facts)
	}
	html.Reset()
	if err := replay.WriteHTML(&html); err != nil || !strings.Contains(html.String(), fixed.TargetSHA[:12]) {
		t.Fatal("missing commit", err)
	}
	reverse, err := CheckBetween(root, "HEAD", "cycle", false)
	if err != nil || reverse.Trace(root) == nil {
		t.Fatal("reverse range must not be attributed")
	}
	local, err := Check(root, "HEAD")
	if err != nil || local.Cycles != 1 {
		t.Fatal("local edits must remain intact", err)
	}

}

func TestCodeWrittenTwiceIsToldToWhoWroteIt(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("AST_METRICS_ARCHITECTURE_CACHE", "off")
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	body := ""
	for _, name := range []string{"subtotal", "shipping", "discount", "taxes", "rounding", "currency", "total"} {
		body += "    " + name + "_of_the_order = compute_" + name + "(order, customer, " + name + "_rules)\n"
	}
	write(t, root, "shop/cart.py", "def total(order, customer):\n"+body+"    return total_of_the_order\n")
	write(t, root, "billing/invoice.py", "def number():\n    return next_number_of_the_year()\n")
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "first")

	// The same seven lines, written again in a file that existed and in one
	// that did not.
	write(t, root, "billing/invoice.py", "def number():\n    return next_number_of_the_year()\n\ndef amount(order, customer):\n"+body+"    return total_of_the_order\n")
	change, err := Check(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(change.Copies) != 1 || change.Copies[0].File != "billing/invoice.py" || change.Copies[0].Line != 5 || change.Copies[0].In != "shop/cart.py" || change.Copies[0].At != 2 || change.Copied != 8 {
		t.Fatalf("copies = %+v (%d lines)", change.Copies, change.Copied)
	}
	if change.Broke() {
		t.Error("a copy is told, it does not break the architecture")
	}
	if text := change.Text(); !strings.Contains(text, "billing/invoice.py:5 holds 8 lines that already exist in shop/cart.py:2") {
		t.Errorf("text = %s", text)
	}
	// What was there before is nobody's paste.
	git("add", ".")
	git("commit", "-q", "-m", "second")
	if after, _ := Check(root, "HEAD"); after == nil || len(after.Copies) != 0 {
		t.Errorf("nothing was written since, got %+v", after)
	}
}

func TestDiffPathReadsWhatGitWrites(t *testing.T) {
	for named, want := range map[string]string{
		"b/src/a.go":              "src/a.go",
		"b/a/my file.go\t":        "a/my file.go",
		`"b/a/caf\303\251 \".go"`: "a/café \".go",
		"/dev/null":               "",
		"w/src/a.go":              "",
	} {
		if got := diffPath(named, "b/"); got != want {
			t.Errorf("%q: got %q, want %q", named, got, want)
		}
	}
}

// The package at the root of a project has no directory to be named after. An
// import towards it used to read as an import of nothing.
func TestTheRootHasAName(t *testing.T) {
	t.Setenv("AST_METRICS_ARCHITECTURE_CACHE", "off")
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	git("init", "-q", "-b", "main")
	write(t, dir, "go.mod", "module example.com/shop\n\ngo 1.22\n")
	write(t, dir, "shop.go", "package shop\n\nimport \"example.com/shop/codec\"\n\nvar S = codec.C\n")
	write(t, dir, "codec/c.go", "package codec\n\nvar C = 1\n")
	write(t, dir, "store/s.go", "package store\n\nvar S = 1\n")
	git("add", "-A")
	git("commit", "-qm", "first")
	write(t, dir, "codec/c.go", "package codec\n\nimport \"example.com/shop\"\n\nvar C = shop.S\n")

	change, err := Check(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	text := change.Text()
	for _, want := range []string{"codec now imports ./*, which already depends on it", "codec/c.go imports ./\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing from:\n%s", want, text)
		}
	}
}

// The base branch moves on while the change is written: what it gained or lost
// since is not what the change did.
func TestWhatLandedOnTheBaseIsNotBlamedOnTheBranch(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	git("init", "-q", "-b", "main")
	write(t, root, "a/a.ts", "import {b} from '../b/b'; export const a = b")
	write(t, root, "b/b.ts", "import {a} from '../a/a'; export const b = a")
	write(t, root, "c/c.ts", "export const c = 1")
	git("add", ".")
	git("commit", "-qm", "base")
	git("switch", "-qc", "feature")
	write(t, root, "c/c.ts", "export const c = 2")
	git("commit", "-qam", "feature")
	git("switch", "-q", "main")
	write(t, root, "b/b.ts", "export const b = 1")
	git("commit", "-qam", "break the cycle")
	git("switch", "-q", "feature")
	change, err := Check(root, "main")
	if err != nil {
		t.Fatal(err)
	}
	if change.Broke() || len(change.Facts) != 0 || !change.Moved {
		t.Fatalf("%+v", change)
	}
	exact, err := CheckBetween(root, "main", "feature", false)
	if err != nil {
		t.Fatal(err)
	}
	if exact.Cycles != 1 {
		t.Fatalf("two named revisions are compared as they are: %+v", exact)
	}
}

func TestTraceFollowsABranchThatMergedItsBase(t *testing.T) {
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
	git("init", "-q", "-b", "main")
	write(t, root, "core/money.py", "def zero():\n    return 0\n")
	write(t, root, "shop/cart.py", "def total():\n    return 1\n")
	git("add", ".")
	git("commit", "-qm", "start")
	git("switch", "-qc", "feature")
	write(t, root, "shop/cart.py", "from core import money\n\ndef total():\n    return money.zero()\n")
	git("commit", "-qam", "cart uses money")
	added := git("rev-parse", "HEAD")
	git("switch", "-q", "main")
	write(t, root, "docs/readme.py", "x = 1\n")
	git("add", ".")
	git("commit", "-qm", "unrelated")
	git("switch", "-q", "feature")
	git("merge", "-q", "--no-edit", "main")
	write(t, root, "shop/tax.py", "def rate():\n    return 0\n")
	git("add", ".")
	git("commit", "-qm", "tax")

	change, err := CheckBetween(root, git("merge-base", "main", "feature"), "feature", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := change.Trace(root); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range change.Facts {
		if f.From == "shop" && f.To == "core" {
			found = f.Commit == added
		}
	}
	if !found {
		t.Fatalf("shop -> core not attributed to %s: %+v", added, change.Facts)
	}
}
