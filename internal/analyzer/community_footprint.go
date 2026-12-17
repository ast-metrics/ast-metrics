package analyzer

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// A change is read against the communities of the code as it stands: which
// of them it reaches into, whether it joins two that no dependency joined,
// and whether the communities it touches together are ones the work of the
// year already touched together. A change reaching where the history never
// went either couples two parts of the code that were apart, or is the kind
// of change that has to be made in several places at once (shotgun surgery).

// CommunityFootprint is what a change does to the communities of the code.
type CommunityFootprint struct {
	// Granularity says what a unit is: "class" or "namespace".
	Granularity string `json:"granularity"`
	// Touched are the communities holding a unit the change wrote a line of,
	// the most touched first, the shared kernel last.
	Touched []TouchedCommunity `json:"touched"`
	// Crossings are the dependencies the change adds between two
	// communities that had none, the heaviest first.
	Crossings []CommunityCrossing `json:"crossings,omitempty"`
	// Together are the pairs of communities the change touches together,
	// with what the history of the year says of them, at most
	// footprintMaxPairs. Pairs counts them all, Familiar the ones the
	// history already changes together, Unprecedented the ones no commit
	// touched together although both were often changed.
	Together      []CommunityPair `json:"together,omitempty"`
	Pairs         int             `json:"pairs"`
	Familiar      int             `json:"familiar"`
	Unprecedented int             `json:"unprecedented"`
	// HistoryAvailable is false when the history could not be read: the
	// pairs then say nothing of it.
	HistoryAvailable bool `json:"historyAvailable"`
}

// TouchedCommunity is a community a change wrote into.
type TouchedCommunity struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Shared bool   `json:"shared,omitempty"`
	// Units are the labels of the units written, at most footprintMaxUnits;
	// UnitCount counts them all.
	Units     []string `json:"units"`
	UnitCount int      `json:"unitCount"`
	// Files are the files written that hold them, from the root of the
	// repository, sorted, at most footprintMaxUnits.
	Files []string `json:"files"`
}

// CommunityCrossing is a dependency a change adds from one community to
// another it did not use.
type CommunityCrossing struct {
	From   string `json:"from"`
	To     string `json:"to"`
	FromID string `json:"fromId"`
	ToID   string `json:"toId"`
	// Carriers are the pairs of units behind it, by their labels, the
	// heaviest first, at most footprintMaxCarriers; CarrierCount counts
	// them all, and Weight the references they make.
	Carriers     []UnitLinkExport `json:"carriers"`
	CarrierCount int              `json:"carrierCount"`
	Weight       int              `json:"weight"`
	// File is where the first carrier is written, from the root of the
	// repository: the file of its class, or the first file of its package
	// the change wrote. Line is the line the class opens on, 0 for a
	// package.
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	// Mutual is true when To already depended on From: the two communities
	// now depend on each other.
	Mutual bool `json:"mutual,omitempty"`
}

// CommunityPair is two communities a change touches together.
type CommunityPair struct {
	A   string `json:"a"`
	B   string `json:"b"`
	AID string `json:"aId"`
	BID string `json:"bId"`
	// Commits is the number of commits of the year touching both; CommitsA
	// and CommitsB the ones touching each.
	Commits  int `json:"commits"`
	CommitsA int `json:"commitsA"`
	CommitsB int `json:"commitsB"`
	// Verdict is "familiar" when the history already changes them together,
	// "unprecedented" when it never did although both were changed often
	// enough for that to mean something, "rare" otherwise.
	Verdict string `json:"verdict"`
}

// Verdicts of a pair of communities touched together.
const (
	PairFamiliar      = "familiar"
	PairUnprecedented = "unprecedented"
	PairRare          = "rare"
)

// Thresholds of the footprint of a change.
const (
	// A community changed by fewer commits than this over the year has had
	// little occasion to change with any other: that no commit joined it to
	// another says nothing. Ten is about one commit a month, twice the
	// historyMinCoChange shared commits that make two communities familiar.
	footprintMinCommits = 10
	// A unit at least this many other communities used before the change
	// is part of the surface its community offers: one more user is not a
	// boundary crossed for the first time. Two is one short of the three
	// namespaces (sharedMinCommunities) whose use puts a unit in the shared
	// kernel.
	footprintOpenUnitUsers = 2
	// At most this many units are named per touched community, this many
	// references per crossing, this many crossings and this many pairs:
	// past them, the reader has the picture and the JSON has the rest.
	footprintMaxUnits     = 5
	footprintMaxCarriers  = 3
	footprintMaxCrossings = 5
	footprintMaxPairs     = 10
)

// CommunitiesOf computes the communities of a project the way the report
// does for the whole of it, and nothing else: the aggregate holds the files,
// the namespaces the graph reduces them to and the communities. The report
// computes them again per class, per language and per folder, which a
// change, read against the whole project, has no use for.
func CommunitiesOf(files []*pb.File, gitSummaries []ResultOfGitAnalysis) *Aggregated {
	aggregated := newAggregated()
	aggregated.ConcernedFiles = append(aggregated.ConcernedFiles, files...)
	sortFilesByPath(aggregated.ConcernedFiles)
	aggregated.ResultOfGitAnalysis = gitSummaries
	NewGraphAggregator().Calculate(&aggregated)
	NewCommunityAggregator().Calculate(&aggregated)
	return &aggregated
}

// CodeChange is a change of the code, as its footprint reads it.
type CodeChange struct {
	// Base holds the files of the revision the change is compared with.
	Base []*pb.File
	// HeadRoot and BaseRoot are the roots of the repository in each version.
	HeadRoot, BaseRoot string
	// Written holds the lines the change wrote, per file named from the root
	// of the repository, with no span for a file written whole.
	Written map[string][][2]int
	// Renamed gives, for a file the change moved, its name now from its
	// name before, both from the root of the repository.
	Renamed map[string]string
}

// FootprintOfChange projects a change onto the communities of head, the
// aggregate they were computed on. It returns nil when head has none.
func FootprintOfChange(head *Aggregated, change CodeChange) *CommunityFootprint {
	if head == nil || head.Community == nil || len(head.Community.Communities) == 0 {
		return nil
	}
	headRoot, written := change.HeadRoot, change.Written
	cm := head.Community
	g := buildUnitGraph(head)
	byID := map[string]*Community{}
	for _, c := range cm.Communities {
		byID[c.ID] = c
	}
	relative := func(path, root string) string {
		if rel, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
		return filepath.ToSlash(path)
	}

	touched := touchedUnits(head.ConcernedFiles, g, cm, headRoot, written, relative)
	footprint := &CommunityFootprint{Granularity: cm.Granularity, HistoryAvailable: cm.HistoryAvailable, Touched: []TouchedCommunity{}}
	units := map[string][]string{}
	for unit := range touched {
		id := cm.NodeToCommunity[unit]
		units[id] = append(units[id], unit)
	}
	for _, id := range slices.SortedFunc(maps.Keys(units), compareIDs) {
		members := units[id]
		labels := slices.Sorted(slices.Values(labelsOf(members, cm.Labels)))
		if len(labels) > footprintMaxUnits {
			labels = labels[:footprintMaxUnits]
		}
		files := map[string]struct{}{}
		for _, unit := range members {
			for path := range g.FilesOf[unit] {
				if _, written := written[relative(path, headRoot)]; written {
					files[relative(path, headRoot)] = struct{}{}
				}
			}
		}
		paths := slices.Sorted(maps.Keys(files))
		if len(paths) > footprintMaxUnits {
			paths = paths[:footprintMaxUnits]
		}
		footprint.Touched = append(footprint.Touched, TouchedCommunity{
			ID: id, Name: byID[id].ShortName, Shared: id == SharedID, Units: labels, UnitCount: len(members), Files: paths,
		})
	}
	slices.SortStableFunc(footprint.Touched, func(x, y TouchedCommunity) int {
		if x.Shared != y.Shared {
			if x.Shared {
				return 1
			}
			return -1
		}
		return y.UnitCount - x.UnitCount
	})

	footprint.Crossings = crossingsOf(cm, g, change, head.NamespaceReducers, touched, relative)
	footprint.Together = pairsOf(cm, footprint.Touched)
	footprint.Pairs = len(footprint.Together)
	for _, pair := range footprint.Together {
		switch pair.Verdict {
		case PairFamiliar:
			footprint.Familiar++
		case PairUnprecedented:
			footprint.Unprecedented++
		}
	}
	if len(footprint.Together) > footprintMaxPairs {
		footprint.Together = footprint.Together[:footprintMaxPairs]
	}
	return footprint
}

// touchedUnits finds the units placed in a community the change wrote a
// line of. A line inside a class belongs to the class; a line outside every
// class (an import, code at the top of the file) to the unit the dependency
// graph gives it: the file or the package when they are units, the first
// type of the file otherwise, the way a dependency written there is given.
func touchedUnits(files []*pb.File, g *unitGraph, cm *CommunityMetrics, root string, written map[string][][2]int, relative func(string, string) string) map[string]bool {
	unitsOfFile := map[string][]string{}
	for _, unit := range g.Units {
		if _, placed := cm.NodeToCommunity[unit]; !placed {
			continue
		}
		for path := range g.FilesOf[unit] {
			unitsOfFile[path] = append(unitsOfFile[path], unit)
		}
	}
	touched := map[string]bool{}
	for _, file := range files {
		if file == nil || file.Stmts == nil {
			continue
		}
		spans, changed := written[relative(file.Path, root)]
		candidates := unitsOfFile[file.Path]
		if !changed || len(candidates) == 0 {
			continue
		}
		if spans == nil {
			for _, unit := range candidates {
				touched[unit] = true
			}
			continue
		}
		types := typeSpansOf(file)
		var whole, classes []string
		for _, unit := range candidates {
			if g.IsClass[unit] {
				classes = append(classes, unit)
			} else {
				whole = append(whole, unit)
			}
		}
		for _, span := range spans {
			inside := false
			for _, unit := range classes {
				if at, ok := types.spans[unit]; ok && at[0] <= span[1] && at[1] >= span[0] {
					touched[unit] = true
					inside = true
				}
			}
			if inside {
				continue
			}
			for _, unit := range whole {
				touched[unit] = true
			}
			if len(whole) > 0 {
				continue
			}
			for _, name := range types.order {
				if slices.Contains(classes, name) {
					touched[name] = true
					break
				}
			}
		}
	}
	return touched
}

// typeSpans gives the lines of each type a file declares, by qualified
// name, and the order they are declared in: classes first, then
// interfaces, the order the project index reads them in.
type typeSpans struct {
	spans map[string][2]int
	order []string
}

func typeSpansOf(file *pb.File) typeSpans {
	types := typeSpans{spans: map[string][2]int{}}
	add := func(name *pb.Name, at *pb.StmtLocationInFile) {
		if name == nil || name.Qualified == "" {
			return
		}
		if _, seen := types.spans[name.Qualified]; seen {
			return
		}
		types.order = append(types.order, name.Qualified)
		if at != nil && at.StartLine > 0 {
			types.spans[name.Qualified] = [2]int{int(at.StartLine), int(max(at.EndLine, at.StartLine))}
		}
	}
	for _, class := range engine.GetClassesInFile(file) {
		if class != nil {
			add(class.Name, class.Location)
		}
	}
	var interfaces func(stmts *pb.Stmts)
	interfaces = func(stmts *pb.Stmts) {
		if stmts == nil {
			return
		}
		for _, itf := range stmts.StmtInterface {
			if itf != nil {
				add(itf.Name, itf.Location)
			}
		}
		for _, ns := range stmts.StmtNamespace {
			if ns != nil {
				interfaces(ns.Stmts)
			}
		}
	}
	interfaces(file.Stmts)
	return types
}

// crossingsOf finds the dependencies between communities head has and base
// did not, read through the communities of head: base is projected on them,
// a unit by its id, or, when it no longer exists under that name, by the
// community of the file that declared it, followed through a rename. Only
// the references written by a unit the change touched count: an edge that
// appears without any of its units being written is an artefact of the
// projection, not the change. Nor does a reference to a unit other
// communities already reached: it is part of what its community offers.
func crossingsOf(cm *CommunityMetrics, g *unitGraph, change CodeChange, reducers engine.NamespaceReducers, touched map[string]bool, relative func(string, string) string) []CommunityCrossing {
	if len(change.Base) == 0 || len(touched) == 0 {
		return nil
	}
	headRoot := change.HeadRoot
	before := buildUnitGraph(&Aggregated{ConcernedFiles: change.Base, NamespaceReducers: reducers})
	if before.Granularity != g.Granularity {
		// the units of one version are not the units of the other
		return nil
	}
	communityOfPath := map[string]string{}
	for path, ids := range cm.FileCommunities {
		if len(ids) == 1 {
			communityOfPath[relative(path, headRoot)] = ids[0]
		}
	}
	// the name a file of base has now
	now := func(path string) string {
		rel := relative(path, change.BaseRoot)
		if renamed, ok := change.Renamed[rel]; ok {
			return renamed
		}
		return rel
	}
	project := func(unit string) string {
		if id, ok := cm.NodeToCommunity[unit]; ok {
			return id
		}
		if before.IsFile[unit] {
			if id, ok := cm.NodeToCommunity[filepath.Join(headRoot, filepath.FromSlash(now(unit)))]; ok {
				return id
			}
		}
		if file := before.FileOf[unit]; file != nil {
			return communityOfPath[now(file.Path)]
		}
		return ""
	}
	had := map[[2]string]bool{}
	// the communities that reached each unit, its own left out
	reachedFrom := map[string]map[string]bool{}
	for a, tos := range before.Out {
		ca := project(a)
		if ca == "" || ca == SharedID {
			continue
		}
		for b := range tos {
			cb := project(b)
			if cb == "" || cb == ca || cb == SharedID {
				continue
			}
			had[[2]string{ca, cb}] = true
			if reachedFrom[b] == nil {
				reachedFrom[b] = map[string]bool{}
			}
			reachedFrom[b][ca] = true
		}
	}

	type carried struct {
		weight int
		ids    []UnitReference
	}
	added := map[[2]string]*carried{}
	for _, a := range slices.Sorted(maps.Keys(g.Out)) {
		ca, placed := cm.NodeToCommunity[a]
		if !placed || ca == SharedID || !touched[a] {
			continue
		}
		for b, w := range g.Out[a] {
			cb, placed := cm.NodeToCommunity[b]
			if !placed || cb == SharedID || cb == ca || had[[2]string{ca, cb}] || len(reachedFrom[b]) >= footprintOpenUnitUsers {
				continue
			}
			key := [2]string{ca, cb}
			if added[key] == nil {
				added[key] = &carried{}
			}
			added[key].weight += w
			added[key].ids = append(added[key].ids, UnitReference{From: a, To: b, Weight: w})
		}
	}
	byID := map[string]*Community{}
	for _, c := range cm.Communities {
		byID[c.ID] = c
	}
	crossings := make([]CommunityCrossing, 0, len(added))
	for key, c := range added {
		slices.SortFunc(c.ids, func(x, y UnitReference) int {
			if x.Weight != y.Weight {
				return y.Weight - x.Weight
			}
			if x.From != y.From {
				return strings.Compare(x.From, y.From)
			}
			return strings.Compare(x.To, y.To)
		})
		first := c.ids[0]
		crossing := CommunityCrossing{
			From: byID[key[0]].ShortName, To: byID[key[1]].ShortName, FromID: key[0], ToID: key[1],
			Weight: c.weight, CarrierCount: len(c.ids), Mutual: had[[2]string{key[1], key[0]}],
		}
		if file := g.FileOf[first.From]; file != nil {
			crossing.File = relative(file.Path, headRoot)
			if at, ok := typeSpansOf(file).spans[first.From]; ok {
				crossing.Line = at[0]
			}
		} else {
			for _, path := range slices.Sorted(maps.Keys(g.FilesOf[first.From])) {
				if _, written := change.Written[relative(path, headRoot)]; written {
					crossing.File = relative(path, headRoot)
					break
				}
			}
		}
		for i, ref := range c.ids {
			if i == footprintMaxCarriers {
				break
			}
			crossing.Carriers = append(crossing.Carriers, UnitLinkExport{From: cm.Labels[ref.From], To: cm.Labels[ref.To], Weight: ref.Weight})
		}
		crossings = append(crossings, crossing)
	}
	slices.SortFunc(crossings, func(x, y CommunityCrossing) int {
		if x.Weight != y.Weight {
			return y.Weight - x.Weight
		}
		if c := compareIDs(x.FromID, y.FromID); c != 0 {
			return c
		}
		return compareIDs(x.ToID, y.ToID)
	})
	if len(crossings) > footprintMaxCrossings {
		crossings = crossings[:footprintMaxCrossings]
	}
	return crossings
}

// pairsOf confronts the communities a change touches together with the
// commits of the year: the shared kernel takes no part, it is touched with
// everything. The unprecedented pairs come first, the most active first:
// the more both were changed, the more telling it is that never together.
func pairsOf(cm *CommunityMetrics, touched []TouchedCommunity) []CommunityPair {
	if !cm.HistoryAvailable {
		return nil
	}
	byID := map[string]*Community{}
	for _, c := range cm.Communities {
		byID[c.ID] = c
	}
	ids := []string{}
	for _, t := range touched {
		if !t.Shared {
			ids = append(ids, t.ID)
		}
	}
	slices.SortFunc(ids, compareIDs)
	pairs := []CommunityPair{}
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			ca, cb := byID[a], byID[b]
			pair := CommunityPair{
				A: ca.ShortName, B: cb.ShortName, AID: a, BID: b,
				Commits: cm.coChanges[a][b], CommitsA: ca.HistoryCommits, CommitsB: cb.HistoryCommits,
			}
			switch {
			case pair.Commits >= historyMinCoChange:
				pair.Verdict = PairFamiliar
			case pair.Commits == 0 && min(pair.CommitsA, pair.CommitsB) >= footprintMinCommits:
				pair.Verdict = PairUnprecedented
			default:
				pair.Verdict = PairRare
			}
			pairs = append(pairs, pair)
		}
	}
	rank := map[string]int{PairUnprecedented: 0, PairFamiliar: 1, PairRare: 2}
	slices.SortStableFunc(pairs, func(x, y CommunityPair) int {
		if rank[x.Verdict] != rank[y.Verdict] {
			return rank[x.Verdict] - rank[y.Verdict]
		}
		if x.Verdict == PairUnprecedented {
			return min(y.CommitsA, y.CommitsB) - min(x.CommitsA, x.CommitsB)
		}
		return y.Commits - x.Commits
	})
	return pairs
}
