package analyzer

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	phpengine "github.com/ast-metrics/ast-metrics/internal/engine/php"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// A change is read against the communities the report draws: the short way
// to them must find the same ones.
func TestCommunitiesOfFindsTheCommunitiesOfTheReport(t *testing.T) {
	sources := append(
		phpTightModule(`App\Billing`, map[string][]string{"A": {`App\Catalog\D`}}),
		phpTightModule(`App\Catalog`, map[string][]string{"B": {`App\Shipping\C`}})...,
	)
	sources = append(sources, phpTightModule(`App\Shipping`, nil)...)
	files := make([]*pb.File, 0, len(sources))
	for _, source := range sources {
		files = append(files, parsedBy(t, &phpengine.PhpRunner{}, source))
	}
	report := NewAggregator(files, nil).Aggregates().Combined.Community
	short := CommunitiesOf(files, nil).Community
	if short == nil || report == nil {
		t.Fatal("expected communities")
	}
	if !reflect.DeepEqual(short.NodeToCommunity, report.NodeToCommunity) || !reflect.DeepEqual(short.Edges, report.Edges) {
		t.Errorf("communities differ:\n%v\n%v", short.NodeToCommunity, report.NodeToCommunity)
	}
	if len(report.Communities) < 2 {
		t.Errorf("expected several communities, got %d", len(report.Communities))
	}
}

// project parses PHP modules, each class in a file of its own named after
// its namespace under root, and gives each file the commits named for it.
func project(t *testing.T, root string, modules map[string]map[string][]string, commits map[string][]string) []*pb.File {
	t.Helper()
	files := []*pb.File{}
	for _, namespace := range slices.Sorted(maps.Keys(modules)) {
		for i, source := range phpTightModule(`App\`+namespace, modules[namespace]) {
			file := parsedBy(t, &phpengine.PhpRunner{}, source)
			file.Path = root + "/src/" + namespace + "/" + string(rune('A'+i)) + ".php"
			rel := strings.TrimPrefix(file.Path, root+"/")
			file.Commits = &pb.Commits{}
			for _, hash := range commits[rel] {
				file.Commits.Commits = append(file.Commits.Commits, &pb.Commit{Hash: hash})
			}
			files = append(files, file)
		}
	}
	return files
}

func TestTheFootprintOfAChange(t *testing.T) {
	commits := map[string][]string{}
	add := func(prefix string, n int, paths ...string) {
		for i := 0; i < n; i++ {
			for _, path := range paths {
				commits[path] = append(commits[path], fmt.Sprintf("%s%d", prefix, i))
			}
		}
	}
	// Billing and Catalog often change together; Billing and Shipping are
	// both worked on, never together.
	add("bc", 6, "src/Billing/A.php", "src/Catalog/A.php")
	add("b", 10, "src/Billing/B.php", "src/Billing/C.php")
	add("s", 10, "src/Shipping/A.php", "src/Shipping/B.php")

	before := map[string]map[string][]string{
		"Billing":  {"A": {`App\Catalog\D`}},
		"Catalog":  {"B": {`App\Shipping\C`}},
		"Shipping": {},
	}
	// Billing starts using Shipping
	after := map[string]map[string][]string{
		"Billing":  {"A": {`App\Catalog\D`, `App\Shipping\D`}},
		"Catalog":  {"B": {`App\Shipping\C`}},
		"Shipping": {},
	}
	base := project(t, "/base", before, nil)
	head := CommunitiesOf(project(t, "/head", after, commits), nil)
	cm := head.Community
	billing, catalog, shipping := cm.NodeToCommunity[`App\Billing\A`], cm.NodeToCommunity[`App\Catalog\A`], cm.NodeToCommunity[`App\Shipping\A`]
	if billing == catalog || billing == shipping || catalog == shipping || billing == "" {
		t.Fatalf("expected three communities, got %v", cm.NodeToCommunity)
	}

	footprint := FootprintOfChange(head, CodeChange{
		Base: base, HeadRoot: "/head", BaseRoot: "/base",
		Written: map[string][][2]int{"src/Billing/A.php": nil, "src/Catalog/D.php": nil, "src/Shipping/D.php": {{1, 1}}},
	})
	if footprint == nil {
		t.Fatal("expected a footprint")
	}
	touched := map[string][]string{}
	for _, c := range footprint.Touched {
		touched[c.ID] = c.Units
	}
	if want := map[string][]string{billing: {"A"}, catalog: {"D"}, shipping: {"D"}}; !reflect.DeepEqual(touched, want) {
		t.Errorf("touched = %v, want %v", touched, want)
	}

	if len(footprint.Crossings) != 1 {
		t.Fatalf("crossings = %+v", footprint.Crossings)
	}
	crossing := footprint.Crossings[0]
	if crossing.FromID != billing || crossing.ToID != shipping || crossing.Mutual || crossing.File != "src/Billing/A.php" || crossing.Line == 0 {
		t.Errorf("crossing = %+v", crossing)
	}
	if len(crossing.Carriers) != 1 || crossing.Carriers[0].From != "A" || crossing.Carriers[0].To != "D" {
		t.Errorf("carriers = %+v", crossing.Carriers)
	}

	verdicts := map[[2]string]string{}
	for _, pair := range footprint.Together {
		verdicts[[2]string{pair.AID, pair.BID}] = pair.Verdict
		verdicts[[2]string{pair.BID, pair.AID}] = pair.Verdict
	}
	if verdicts[[2]string{billing, catalog}] != PairFamiliar || verdicts[[2]string{billing, shipping}] != PairUnprecedented || verdicts[[2]string{catalog, shipping}] != PairRare {
		t.Errorf("pairs = %+v", footprint.Together)
	}
	if footprint.Pairs != 3 || footprint.Familiar != 1 || footprint.Unprecedented != 1 {
		t.Errorf("counts = %d pairs, %d familiar, %d unprecedented", footprint.Pairs, footprint.Familiar, footprint.Unprecedented)
	}

	// Nothing written, nothing touched; a base unknown, no crossing told.
	if quiet := FootprintOfChange(head, CodeChange{HeadRoot: "/head", Written: map[string][][2]int{}}); len(quiet.Touched) != 0 || len(quiet.Crossings) != 0 {
		t.Errorf("quiet = %+v", quiet)
	}
}

// The dependency already ran the other way: the two communities now depend
// on each other. The class that carried it was moved and renamed by the
// change: its file is followed to its new name.
func TestACrossingAgainstAnExistingOneIsMutual(t *testing.T) {
	modules := map[string]map[string][]string{"Billing": {}, "Shipping": {}}
	base := project(t, "/base", modules, nil)
	old := parsedBy(t, &phpengine.PhpRunner{}, phpClass(`App\Legacy`, "Old", `App\Billing\D`, `App\Shipping\B`))
	old.Path = "/base/src/Old.php"
	base = append(base, old)

	after := map[string]map[string][]string{
		"Billing":  {"A": {`App\Shipping\D`}},
		"Shipping": {"A": {`App\Billing\D`}},
	}
	head := CommunitiesOf(project(t, "/head", after, nil), nil)
	change := CodeChange{
		Base: base, HeadRoot: "/head", BaseRoot: "/base",
		Written: map[string][][2]int{"src/Billing/A.php": nil, "src/Shipping/A.php": nil},
		Renamed: map[string]string{"src/Old.php": "src/Shipping/A.php"},
	}
	footprint := FootprintOfChange(head, change)
	billing := head.Community.NodeToCommunity[`App\Billing\A`]
	var crossing *CommunityCrossing
	for i := range footprint.Crossings {
		if footprint.Crossings[i].FromID == billing {
			crossing = &footprint.Crossings[i]
		}
	}
	if crossing == nil || !crossing.Mutual {
		t.Fatalf("crossings = %+v", footprint.Crossings)
	}
	// Shipping already used Billing, through the class that moved
	for _, c := range footprint.Crossings {
		if c.ToID == billing {
			t.Errorf("Shipping used Billing before the change: %+v", c)
		}
	}
	if footprint.HistoryAvailable || len(footprint.Together) != 0 {
		t.Errorf("no history, no pair judged: %+v", footprint.Together)
	}

	// without the rename, the old class is lost and nothing ran the other way
	change.Renamed = nil
	for _, c := range FootprintOfChange(head, change).Crossings {
		if c.FromID == billing && c.Mutual {
			t.Errorf("the rename is what tells the dependency ran the other way: %+v", c)
		}
	}
}

// A line inside a class is the class's; a line outside every class, an
// import, goes to the first class of the file, the one a dependency written
// there is given to.
func TestALineBelongsToTheClassAroundIt(t *testing.T) {
	class := func(name string, from, to int32) *pb.StmtClass {
		return &pb.StmtClass{Name: &pb.Name{Short: name, Qualified: `App\` + name}, Location: &pb.StmtLocationInFile{StartLine: from, EndLine: to}}
	}
	file := &pb.File{Path: "/r/src/Two.php", Stmts: &pb.Stmts{StmtClass: []*pb.StmtClass{class("First", 5, 20), class("Second", 22, 40)}}}
	g := &unitGraph{
		Units:   []string{`App\First`, `App\Second`},
		IsClass: map[string]bool{`App\First`: true, `App\Second`: true},
		FilesOf: map[string]map[string]struct{}{`App\First`: {file.Path: {}}, `App\Second`: {file.Path: {}}},
	}
	cm := &CommunityMetrics{NodeToCommunity: map[string]string{`App\First`: "0", `App\Second`: "1"}}
	relative := func(path, root string) string { return strings.TrimPrefix(path, root+"/") }
	for spans, want := range map[string][]string{
		"30-31": {`App\Second`},
		"2-2":   {`App\First`},
		"19-23": {`App\First`, `App\Second`},
	} {
		var from, to int
		fmt.Sscanf(spans, "%d-%d", &from, &to)
		touched := touchedUnits([]*pb.File{file}, g, cm, "/r", map[string][][2]int{"src/Two.php": {{from, to}}}, relative)
		if got := slices.Sorted(maps.Keys(touched)); !reflect.DeepEqual(got, want) {
			t.Errorf("lines %s: got %v, want %v", spans, got, want)
		}
	}
}
