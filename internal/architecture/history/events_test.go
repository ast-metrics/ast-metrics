package history

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
)

// model builds a project where every directory holds n files of 100 lines,
// each importing the shared package.
func model(dirs map[string]int) *arch.Model {
	g := &codegraph.Graph{Imports: map[string][]string{}}
	g.Files = append(g.Files, codegraph.File{Path: "shared/shared.go", Language: "Golang", Lines: 100})
	for dir, n := range dirs {
		for i := 0; i < n; i++ {
			path := fmt.Sprintf("%s/f%d.go", dir, i)
			g.Files = append(g.Files, codegraph.File{Path: path, Language: "Golang", Lines: 100})
			g.Imports[path] = []string{"shared/shared.go"}
		}
	}
	return arch.Build(g, arch.Options{})
}

// moved says git saw the n files of a directory move to another, from the
// index start on in the target.
func moved(into map[string]string, from, to string, first, n int) map[string]string {
	for i := 0; i < n; i++ {
		into[fmt.Sprintf("%s/f%d.go", from, first+i)] = fmt.Sprintf("%s/f%d.go", to, i)
	}
	return into
}

func told(events []Event) []string {
	var out []string
	for _, e := range events {
		out = append(out, fmt.Sprintf("%s %v -> %v", e.Kind, e.From, e.To))
	}
	return out
}

func TestBetweenTellsARenameFromABirthAndADeath(t *testing.T) {
	before := model(map[string]int{"app/billing": 4, "app/old": 4})
	after := model(map[string]int{"app/invoicing": 4, "app/fresh": 4})
	got := told(between(1, before, after, 40, moved(map[string]string{}, "app/billing", "app/invoicing", 0, 4)))
	want := []string{"renamed [app/billing] -> [app/invoicing]", "removed [app/old] -> []", "born [] -> [app/fresh]"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBetweenTellsASplitAMergeAndAnExtraction(t *testing.T) {
	before := model(map[string]int{"app/services": 6, "app/mail": 3, "app/notify": 6, "app/core": 8})
	after := model(map[string]int{"app/catalog": 3, "app/roleplay": 3, "app/notify": 9, "app/core": 5, "app/kernel": 3})
	files := moved(map[string]string{}, "app/services", "app/catalog", 0, 3)
	moved(files, "app/services", "app/roleplay", 3, 3)
	files["app/mail/f0.go"], files["app/mail/f1.go"], files["app/mail/f2.go"] = "app/notify/f6.go", "app/notify/f7.go", "app/notify/f8.go"
	moved(files, "app/core", "app/kernel", 5, 3)
	got := told(between(1, before, after, 40, files))
	want := []string{
		"extracted [app/core] -> [app/kernel]",
		"merged [app/mail] -> [app/notify]",
		"split [app/services] -> [app/catalog app/roleplay]",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCondenseTellsAMoveOfManyAsOne(t *testing.T) {
	var events []Event
	for _, name := range []string{"Cli", "Report", "Ui"} {
		events = append(events, Event{Moment: 2, Kind: Renamed, From: []string{"src/" + name}, To: []string{"internal/" + name}, Files: 2})
	}
	events = append(events, Event{Moment: 2, Kind: Removed, From: []string{"src/A"}, Files: 3}, Event{Moment: 2, Kind: Removed, From: []string{"src/B"}, Files: 3})
	got := condense(events)
	if len(got) != 2 || got[0].Kind != Moved || got[0].Count != 3 || got[0].Files != 6 || got[0].From[0] != "src" || got[0].To[0] != "internal" {
		t.Fatalf("move: %+v", got)
	}
	if got[1].Kind != Removed || len(got[1].From) != 2 || got[1].Files != 6 {
		t.Fatalf("removed: %+v", got[1])
	}
}
