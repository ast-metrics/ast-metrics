// Package architecture reads the architecture a project already has from
// its imports: the components, the layers they sit on, the dependencies
// that run against them, and how all of that came to be.
package architecture

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/history"
	"github.com/ast-metrics/ast-metrics/internal/architecture/render"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

// budget is how many components the map shows before it groups them.
const budget = 20

// Year is how far back the story goes, and points how many moments of it
// are read: one a month.
const (
	Year   = 365 * 24 * time.Hour
	points = 12
)

// Options tell what to read besides the map.
type Options struct {
	// History adds the story of the last year to the page.
	History bool
	// Progress, when set, is told what is being read.
	Progress io.Writer
	// Measure, when set, weighs the code laid out in a directory: every
	// moment of the story is then measured the way the analysis measures
	// today's code. Scope names what it measures, for what is kept of it.
	Measure func(dir string) (Measure, error)
	Scope   string
	// Complexity gives the cognitive complexity of the files, by path from
	// the root of the repository: with it the page tells the hotspots.
	Complexity map[string]int
	// Language selects the language of the architecture page (empty = en).
	Language string
}

// Report is the architecture of a project, ready to be written.
type Report struct {
	// Lead is the verdict, Insight the one thing worth knowing next, and
	// Size the numbers behind them.
	Lead, Insight, Size string
	// HTML is the page: the map, and the story when it was asked for.
	HTML string
	// Rules are the same as instructions for a team or a coding agent.
	Rules string
	// Note says what could not be read, when something could not.
	Note string
	// Map is the same as text, for a terminal, and Smells what was found
	// in it.
	Map    string
	Smells []arch.Smell
	// Stale lists the paths the instructions for coding assistants name
	// and the project does not hold.
	Stale []Stale
	// Rework counts the lines the last year wrote and those rewritten
	// within two weeks; nil when the history could not be read.
	Rework *arch.Rework
	// Drift tells the rules pasted in the instructions of assistants that
	// no longer describe the code.
	Drift []arch.Drift
	// Trend holds the moments of the story, the oldest first. The last is
	// today's, whose measure is left to the caller.
	Trend []Moment
}

// Read reads the architecture of the project a path belongs to.
func Read(path string, opts Options) (*Report, error) {
	r, err := repo.Open(path)
	if err != nil {
		return nil, err
	}
	graph, err := r.Tree()
	if err != nil {
		return nil, err
	}
	m := arch.Build(graph, arch.Options{})
	if len(m.Files) == 0 {
		return nil, fmt.Errorf("no source file found in %s", r.Root)
	}
	// A year of patches takes git a few seconds on a large repository:
	// they are read while the rest is.
	reworked := make(chan *arch.Rework, 1)
	go func() { reworked <- Rework(r, m, time.Now()) }()
	lately := changes(r)
	m.Study(lately)
	m.Weigh(opts.Complexity)
	source := func(path string) []byte {
		content, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(path)))
		if err != nil {
			return nil
		}
		return content
	}
	m.ReadCopies(source)
	m.Stale = Instructions(r)
	m.Rework = <-reworked
	view := m.Map("", budget)
	layers := view.Layers()
	name := filepath.Base(r.Root)
	tr := i18n.New(opts.Language)
	report := &Report{Rules: render.Rules(view, layers), Stale: m.Stale, Rework: m.Rework}
	m.Drift = Drift(r, report.Rules)
	report.Drift = m.Drift
	report.Lead, report.Insight, report.Size = render.VerdictForLanguage(view, layers, tr)
	report.Map, report.Smells = render.Text(view, layers, false), view.Smells(layers)
	if opts.History {
		switch story, err := history.Run(r, history.Options{Points: points, Since: Year, Budget: budget, Pictures: true, Progress: opts.Progress}); {
		case !r.Git:
			report.Note = "The history was left out: " + r.Root + " is not a git repository."
		case err != nil:
			report.Note = "The history was left out: " + err.Error() + "."
		default:
			if story.Head != nil {
				story.Head.Study(lately)
				story.Head.Weigh(opts.Complexity)
				story.Head.ReadCopies(source)
				story.Head.Stale = m.Stale
				story.Head.Rework = m.Rework
				story.Head.Drift = m.Drift
			}
			report.HTML = history.HTMLForLanguage(name, story, tr)
			report.Trend = trend(r, story, opts)
			return report, nil
		}
	}
	report.HTML = render.NewPageForLanguage(name, time.Now().Format("2 January 2006"), m, budget, tr).HTML()
	return report, nil
}

// changes reads the commits of the last year: who made each, and the files
// it touched. Merges are left out, as is everything outside a repository.
func changes(r *repo.Repo) []arch.Change {
	if !r.Git {
		return nil
	}
	// A shallow clone holds the last commits only: what it tells of a
	// year would be wrong, so it tells nothing.
	if shallow, err := r.Git_("rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(shallow) == "true" {
		return nil
	}
	out, err := r.Git_("log", fmt.Sprintf("--since=%d", time.Now().Add(-Year).Unix()), "--no-merges", "--name-only", "--format=%x01%aN%x00%aE%x00%B%x00")
	if err != nil {
		return nil
	}
	var found []arch.Change
	for _, entry := range strings.Split(out, "\x01") {
		fields := strings.SplitN(entry, "\x00", 4)
		if len(fields) < 4 {
			continue
		}
		change := arch.Change{Author: strings.TrimSpace(fields[0])}
		change.Assisted = Assisted(change.Author, fields[1], fields[2])
		for _, name := range strings.Split(fields[3], "\n") {
			if name = strings.TrimSpace(name); name != "" {
				change.Files = append(change.Files, name)
			}
		}
		if change.Author != "" && len(change.Files) > 0 {
			found = append(found, change)
		}
	}
	return found
}

// assistants are the names coding assistants sign a commit with, as its
// author or in a Co-authored-by trailer, in lower case. They follow the
// patterns two censuses of agent commits publish (Robbes et al., "Agentic
// Much?", 2026; Khosravani and Mockus, 2026), less those that also name
// people or tools that review code without writing it.
var assistants = []string{
	"claude", "copilot", "copilot-swe-agent", "cursor", "cursoragent", "codex", "chatgpt", "devin", "devin-ai-integration", "aider",
	"gemini", "gemini-cli", "gemini-code-assist", "jules", "google-labs-jules", "windsurf", "windsurf-bot", "cascade", "codeium", "amazon q", "kiro",
	"openhands", "openhands-agent", "sweep", "sweep-ai", "tabnine", "cody", "amp", "cline", "junie", "jetbrains-junie", "roo code", "roomote-agent",
	"kilo code", "opencode", "opencode-agent", "qwen-coder", "open-swe", "gru-agent", "gpt-engineer", "factory-droid", "codegen-sh", "ai assistant",
}

// addresses are the mail addresses assistants commit or co-author with.
var addresses = []string{
	"@anthropic.com", "cursoragent@cursor.com", "codex@openai.com", "chatgpt@openai.com", "chatgpt@chatgpt.com", "aider@aider.chat",
	"jules@users.noreply.github.com", "cascade@windsurf.ai", "openhands@all-hands.dev", "@ampcode.com", "noreply@opencode.ai",
	"roomote@roocode.com", "qwen-coder@alibabacloud.com", "kiro@aws.amazon.com", "kiro-noreply@amazon.com", "kiro-agent@amazon.com",
	"crush@charm.land", "vibe@mistral.ai", "noreply@warp.dev", "+copilot@users.noreply.github.com",
}

// marks are what an assistant leaves in a message besides its name.
var marks = []string{"generated with [claude code]", "generated with claude code", "claude-session:", "🤖 generated with", "generated by copilot", "generated by codex", "generated by replit", "replit-commit-author:"}

// Assisted tells whether a commit names a coding assistant: as its author,
// as a co-author, or by the line the assistant signs its messages with. A
// commit written with one and that does not say so cannot be told, and
// those squashed on merge lose what they said: what this counts is a floor.
func Assisted(author, email, message string) bool {
	if assistant(author, email) {
		return true
	}
	lower := strings.ToLower(message)
	for _, mark := range marks {
		if strings.Contains(lower, mark) {
			return true
		}
	}
	for _, line := range strings.Split(lower, "\n") {
		line = strings.TrimSpace(line)
		for _, trailer := range []string{"co-authored-by:", "assisted-by:"} {
			if !strings.HasPrefix(line, trailer) {
				continue
			}
			name, mail, _ := strings.Cut(strings.TrimPrefix(line, trailer), "<")
			if assistant(name, mail) {
				return true
			}
		}
	}
	return false
}

// machine are the words that, beside the name of an assistant, tell it is
// not a person: "Claude Opus 4.5", "Cursor Agent", "GitHub Copilot".
var machine = map[string]bool{"agent": true, "code": true, "ai": true, "bot": true, "cli": true, "assistant": true, "github": true, "opus": true, "sonnet": true, "haiku": true, "pro": true, "flash": true}

// assistant tells whether a name and an address are those of a coding
// assistant. A person can be called Claude, Cody or Jules: the name counts
// when it stands alone, is a bot's, or comes with a word no person bears.
func assistant(name, mail string) bool {
	name, mail = strings.ToLower(strings.TrimSpace(name)), strings.ToLower(mail)
	for _, address := range addresses {
		if strings.Contains(mail, address) {
			return true
		}
	}
	// aider signs "Ada Lovelace (aider)".
	if strings.HasSuffix(name, "(aider)") {
		return true
	}
	known := false
	for _, a := range assistants {
		for at := 0; !known; {
			i := strings.Index(name[at:], a)
			if i < 0 {
				break
			}
			// The name as a word: "amp" is not "example".
			start, end := at+i, at+i+len(a)
			known = (start == 0 || !letter(name[start-1])) && (end == len(name) || !letter(name[end]))
			at = end
		}
	}
	if !known {
		return false
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '-' || r == '(' || r == ')' })
	if len(words) == 1 || strings.HasSuffix(name, "[bot]") {
		return true
	}
	for _, word := range words {
		if machine[word] || strings.ContainsAny(word, "0123456789") {
			return true
		}
	}
	// Every word is the name of an assistant: "roo code", "amazon q".
	for _, a := range assistants {
		if name == a {
			return true
		}
	}
	return false
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' }
