package analyzer

import (
	"regexp"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

// localizeCommunityMetrics translates the human-readable prose carried by the
// community analysis. The analysis itself keeps its stable English wording;
// only the report-facing strings are replaced when another language is asked
// for. Names, identifiers and kinds stay untouched.
func localizeCommunityMetrics(tr *i18n.Translator, cm *CommunityMetrics) {
	if tr == nil || tr.Language() == i18n.DefaultLanguage || cm == nil {
		return
	}
	cm.Verdict = localizeCommunityVerdict(tr, cm.Verdict)
	cm.VerdictNote = localizeCommunityNote(tr, cm.VerdictNote)
	cm.VerdictAside = localizeCommunityNote(tr, cm.VerdictAside)
	for i := range cm.Findings {
		cm.Findings[i].Title = localizeFindingTitle(tr, cm.Findings[i].Title)
		cm.Findings[i].Detail = localizeFindingDetail(tr, cm.Findings[i].Detail)
	}
	for i := range cm.Actions {
		a := &cm.Actions[i]
		a.Title = localizeActionTitle(tr, a.Title)
		a.Detail = localizeActionDetail(tr, a.Detail)
		a.Effort = localizeActionEffort(tr, a.Effort)
		a.Gain = localizeActionGain(tr, a.Gain)
	}
	for i := range cm.Folders {
		cm.Folders[i].Verdict = localizeCommunityVerdict(tr, cm.Folders[i].Verdict)
		cm.Folders[i].VerdictNote = localizeCommunityNote(tr, cm.Folders[i].VerdictNote)
	}
}

func localizeFolderVerdicts(tr *i18n.Translator, folders []FolderCommunities) {
	if tr == nil || tr.Language() == i18n.DefaultLanguage {
		return
	}
	for i := range folders {
		folders[i].Verdict = localizeCommunityVerdict(tr, folders[i].Verdict)
		folders[i].VerdictNote = localizeCommunityNote(tr, folders[i].VerdictNote)
	}
}

var (
	reNoteNothing     = regexp.MustCompile(`^The project's own (classes|packages) barely depend on each other: there is nothing to group\.$`)
	reNoteOne         = regexp.MustCompile(`^The (\d+) (classes|packages) that depend on each other do so without a seam: no group of them stands apart from the rest\.$`)
	reNoteKernelHeavy = regexp.MustCompile(`^The shared kernel is heavy: (.*) \((.*)…\) receive (\d+)% of all dependencies\. That is a centre of gravity, not a kernel: anything changing there reaches most of the code\.$`)
	reNoteKernel      = regexp.MustCompile(`^(\d+)% of the dependencies lead to its (.*), used by (\d+) of the (\d+) communities\.$`)
	reNoteHistory     = regexp.MustCompile(`^Only (\d+)% of the commits stay in a single community; the code forms (\d+) of them\.$`)
	reNoteLayers      = regexp.MustCompile(`^(\d+) of the (\d+) communities cut across the namespaces: what changes together sits in several places\.$`)
	reNoteCycle       = regexp.MustCompile(`^(\d+) of the (\d+) communities depend on each other in (.*?)(?:: (.*))?\.$`)
	reNoteSplit       = regexp.MustCompile(`^(\d+) communities, no cycle, (\d+)% of the dependencies cross between them(?:, around a shared kernel of (\d+) (classes|packages))?\.$`)
)

func localizeCommunityVerdict(tr *i18n.Translator, text string) string {
	if text == "" {
		return text
	}
	keys := map[string]string{
		"There is nothing to split here yet.":                              "report.community.verdict.nothing",
		"All the code moves as one piece.":                                 "report.community.verdict.one",
		"A change in the middle of this code reaches everywhere.":          "report.community.verdict.blob",
		"Some of these communities cannot change alone.":                   "report.community.verdict.cycle",
		"Anything changing in the shared kernel reaches most of the code.": "report.community.verdict.kernel",
		"People work across these boundaries, not inside them.":            "report.community.verdict.history",
		"The folders describe layers; the code lives as features.":         "report.community.verdict.layers",
		"This code can be split and worked on in pieces.":                  "report.community.verdict.split",
	}
	if key, ok := keys[text]; ok {
		return tr.T(key)
	}
	return text
}

func localizeCommunityNote(tr *i18n.Translator, text string) string {
	if text == "" {
		return text
	}
	if m := reNoteNothing.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.note.nothing", map[string]any{"unitWord": zhUnitWord(m[1])})
	}
	if m := reNoteOne.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.note.one", map[string]any{"count": m[1], "unitWord": zhUnitWord(m[2])})
	}
	if m := reNoteKernelHeavy.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.note.kernel_heavy", map[string]any{"size": zhSize(m[1]), "hubs": zhList(m[2]), "share": m[3]})
	}
	if m := reNoteKernel.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.note.kernel", map[string]any{"share": m[1], "size": zhSize(m[2]), "used": m[3], "total": m[4]})
	}
	if m := reNoteHistory.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.note.history", map[string]any{"pct": m[1], "total": m[2]})
	}
	if m := reNoteLayers.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.note.layers", map[string]any{"spread": m[1], "total": m[2]})
	}
	if m := reNoteCycle.FindStringSubmatch(text); m != nil {
		params := map[string]any{"caught": m[1], "total": m[2], "cycles": zhCountPhrase(m[3])}
		base := tr.T("report.community.note.cycle", params)
		if m[4] == "" {
			return base + "。"
		}
		return tr.T("report.community.note.cycle_names", map[string]any{"base": base, "names": zhList(m[4])})
	}
	if m := reNoteSplit.FindStringSubmatch(text); m != nil {
		out := tr.T("report.community.note.split", map[string]any{"total": m[1], "pct": m[2]})
		if m[3] != "" {
			out += tr.T("report.community.note.split_kernel", map[string]any{"size": zhSize(m[3] + " " + m[4])})
		}
		return out + "。"
	}
	return text
}

var (
	reCycleTwoTitle            = regexp.MustCompile(`^(.+) and (.+) depend on each other$`)
	reCycleTwoDetail           = regexp.MustCompile(`^(.+) uses (.+) in (\d+) places, and (.+) uses (.+) back in (\d+)\. Neither can change or be tested without the other; the lighter direction, (.+) → (.+), is the one to cut\.$`)
	reCycleManyTitle           = regexp.MustCompile(`^(\d+) communities form a dependency cycle$`)
	reCycleManyList            = regexp.MustCompile(`^(.+) each reach the others: none of them can be understood, changed or extracted alone\.$`)
	reCycleManyCut             = regexp.MustCompile(`^(.+) each reach the others: none of them can be understood, changed or extracted alone\. The lightest way out is to cut (.*?) carrying (\d+) references? in all: (.*)\. These are the arrows drawn against the flow of the map\.$`)
	reSharedTitle              = regexp.MustCompile(`^(.+) shared by the whole codebase$`)
	reSharedDetail             = regexp.MustCompile(`^(.+) and the others form the de facto shared kernel: (\d+) communities lean on them and (\d+)% of all dependencies lead there\. This is expected of a kernel; what matters is that it stays small, stable and free of any single feature's rules\.$`)
	reSharedHeavy              = regexp.MustCompile(`^(.+) and the others form the de facto shared kernel\. That is more than a kernel: (\d+)% of all dependencies lead to these (\d+) (classes|packages), which makes them the centre of gravity of the code\. Anything changing there reaches (\d+) (communities|community)\.$`)
	reSharedLeak               = regexp.MustCompile(`^Its classes reach back into (.*), (\d+) references in all\. A kernel that knows its users cannot be changed without them: these references should be inverted or moved out of the kernel\.$`)
	reExposedTitle             = regexp.MustCompile(`^(.+) has no boundary: (\d+) of its (\d+) (classes|packages) are used from outside$`)
	reExposedDetail            = regexp.MustCompile(`^A module can be extracted, or given an interface, only when a few (classes|packages) carry its entries; here (\d+)% of them do, and the rest of the code reaches anywhere into it\. The most used are (.*)\. Gathering the entries behind a few of them would give the module an edge\.$`)
	reSplitTitle               = regexp.MustCompile(`^(.+) is spread across (\d+) communities$`)
	reSplitDetail              = regexp.MustCompile(`^Its (\d+) (classes|packages) follow the code that uses them: (.*)\. The folder gathers several concerns rather than one module; each part could move next to the code it serves\.$`)
	reLayeredDetail            = regexp.MustCompile(`^(\d+) of the (\d+) communities draw from several namespaces \((.*)\.\.\.\)\. Each of them is a slice of the application \((.*)\) cutting through those layers\. This is the usual layout of a framework application; it stays manageable while the layers are thin, and a layout by feature would file each community together\.$`)
	reNamespacesDetail         = regexp.MustCompile(`^(\d+) of the (\d+) communities draw from several namespaces \((.*)\.\.\.\): (.*) each gather classes filed in different places that depend on each other more than on their neighbours\. The namespaces say where the code was put; the communities say how it works together\.$`)
	reSpreadTitle              = regexp.MustCompile(`^(.+) spans (\d+) namespaces$`)
	reSpreadDetail             = regexp.MustCompile(`^Its (\d+) (classes|packages) come from (.*), and depend on each other more than on anything else\. Either they are one module filed in several places, or one of these namespaces leaks into the others\.$`)
	reBridgeTitle              = regexp.MustCompile(`^(.+) links (\d+) communities$`)
	reBridgeDetail             = regexp.MustCompile(`^It sits in (.+) and exchanges (\d+) references with (.*)\. It is a de facto contract between them: a change here reaches all of them, and its interface deserves to be explicit\.$`)
	reHistoryCrossedTitle      = regexp.MustCompile(`^(.+) and (.+) change together$`)
	reHistoryCrossedDetail     = regexp.MustCompile(`^(\d+) of the (\d+) commits touching (.+) also touch (.+?)(, most often (.+) with (.+) \((\d+) times\))?\.( Either the boundary sits in the wrong place, or an abstraction is missing between them: what changes together belongs together\.)?$`)
	reHistoryLooseTitle        = regexp.MustCompile(`^(.+) never changes as a whole$`)
	reHistoryLooseDetail       = regexp.MustCompile(`^Its (\d+) (classes|packages) were touched by (\d+) commits this year, but only (\d+)% of the commits touching several files stayed inside it: the dependencies group them, the work does not\. It is probably a utility bag rather than a module\.$`)
	reOwnershipSplitTitle      = regexp.MustCompile(`^(.+) is changed by (\d+) groups who never touch the same files$`)
	reOwnershipSplitDetail     = regexp.MustCompile(`^Of the commits touching it this year, (.*); no one changed files on both sides\. Either it holds two modules the dependencies tie together, or the knowledge of it is split: a change crossing the line needs both groups\.$`)
	reOwnershipScatteredTitle  = regexp.MustCompile(`^One stream of work spans (\d+) communities$`)
	reOwnershipScatteredDetail = regexp.MustCompile(`^(\d+) commits of one regular contributor spread over (.*), none taking more than (\d+)% of them, while other regular contributors keep to one community\. Either the work is cross-cutting by nature \(an upgrade, a convention applied everywhere\), or to whoever changes them these communities are one module\.$`)
)

func localizeFindingTitle(tr *i18n.Translator, text string) string {
	if text == "" {
		return text
	}
	switch text {
	case "The shared kernel depends on the code that uses it":
		return tr.T("report.community.finding.shared_leak.title")
	case "The namespaces follow layers, the dependencies follow features":
		return tr.T("report.community.finding.layered.title")
	case "The dependencies group the code differently than the namespaces do":
		return tr.T("report.community.finding.namespaces.title")
	}
	if m := reCycleTwoTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.cycle.two.title", map[string]any{"a": m[1], "b": m[2]})
	}
	if m := reCycleManyTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.cycle.many.title", map[string]any{"n": m[1]})
	}
	if m := reSharedTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.shared.title", map[string]any{"size": zhSize(m[1])})
	}
	if m := reExposedTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.exposed.title", map[string]any{"name": m[1], "exposed": m[2], "size": m[3], "unitWord": zhUnitWord(m[4])})
	}
	if m := reSplitTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.split.title", map[string]any{"namespace": m[1], "n": m[2]})
	}
	if m := reSpreadTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.spread.title", map[string]any{"name": m[1], "n": m[2]})
	}
	if m := reBridgeTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.bridge.title", map[string]any{"name": m[1], "n": m[2]})
	}
	if m := reHistoryCrossedTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.history_crossed.title", map[string]any{"a": m[1], "b": m[2]})
	}
	if m := reHistoryLooseTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.history_loose.title", map[string]any{"name": m[1]})
	}
	if m := reOwnershipSplitTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.ownership_split.title", map[string]any{"name": m[1], "n": m[2]})
	}
	if m := reOwnershipScatteredTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.ownership_scattered.title", map[string]any{"n": m[1]})
	}
	return text
}

func localizeFindingDetail(tr *i18n.Translator, text string) string {
	if text == "" {
		return text
	}
	if m := reCycleManyCut.FindStringSubmatch(text); m != nil {
		base := tr.T("report.community.finding.cycle.many.list", map[string]any{"names": zhList(m[1])})
		cut := tr.T("report.community.finding.cycle.cut_suffix", map[string]any{
			"deps": zhDependencyCount(m[2]), "weight": m[3], "cuts": zhList(m[4]),
		})
		return base + cut
	}
	if m := reCycleManyList.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.cycle.many.list", map[string]any{"names": zhList(m[1])})
	}
	if m := reCycleTwoDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.cycle.two.detail", map[string]any{"a": m[1], "b": m[2], "ab": m[3], "ba": m[6]})
	}
	if m := reSharedDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.shared.detail", map[string]any{"hubs": zhList(m[1]), "users": m[2], "share": m[3]})
	}
	if m := reSharedHeavy.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.shared.detail_heavy", map[string]any{"hubs": zhList(m[1]), "share": m[2], "size": m[3], "unitWord": zhUnitWord(m[4]), "communities": m[5]})
	}
	if m := reSharedLeak.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.shared_leak.detail", map[string]any{"names": zhList(m[1]), "total": m[2]})
	}
	if m := reExposedDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.exposed.detail", map[string]any{"unitWord": zhUnitWord(m[1]), "share": m[2], "entries": zhEntries(m[3])})
	}
	if m := reSplitDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.split.detail", map[string]any{"total": m[1], "unitWord": zhUnitWord(m[2]), "parts": zhList(m[3])})
	}
	if m := reLayeredDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.layered.detail", map[string]any{"spread": m[1], "total": m[2], "names": zhList(m[3]), "features": zhList(m[4])})
	}
	if m := reNamespacesDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.namespaces.detail", map[string]any{"spread": m[1], "total": m[2], "names": zhList(m[3]), "features": zhList(m[4])})
	}
	if m := reSpreadDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.spread.detail", map[string]any{"size": m[1], "unitWord": zhUnitWord(m[2]), "parts": zhList(m[3])})
	}
	if m := reBridgeDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.bridge.detail", map[string]any{"community": m[1], "weight": m[2], "names": zhList(m[3])})
	}
	if m := reHistoryCrossedDetail.FindStringSubmatch(text); m != nil {
		where := ""
		if m[5] != "" {
			where = tr.T("report.community.finding.history_crossed.where", map[string]any{"from": m[6], "to": m[7], "n": m[8]})
		}
		detail := tr.T("report.community.finding.history_crossed.detail", map[string]any{"commits": m[1], "total": m[2], "a": m[3], "b": m[4], "where": where})
		if m[9] != "" {
			detail = strings.TrimSuffix(detail, "。")
			detail += tr.T("report.community.finding.history_crossed.lesson")
		}
		return detail
	}
	if m := reHistoryLooseDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.history_loose.detail", map[string]any{"size": m[1], "unitWord": zhUnitWord(m[2]), "commits": m[3], "pct": m[4]})
	}
	if m := reOwnershipSplitDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.ownership_split.detail", map[string]any{"parts": zhOwnershipParts(tr, m[1])})
	}
	if m := reOwnershipScatteredDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.finding.ownership_scattered.detail", map[string]any{"commits": m[1], "names": zhList(m[2]), "pct": m[3]})
	}
	return text
}

var (
	reActionCutTitle     = regexp.MustCompile(`^Cut (.*?) → (.+)$`)
	reActionCutDetail    = regexp.MustCompile(`^It closes a cycle: (\d+) references?, carried by (.*)\.$`)
	reActionMoveTitle    = regexp.MustCompile(`^Move (.+) next to (.+)$`)
	reActionMoveDetail   = regexp.MustCompile(`^They changed together in (\d+) commits? this year while sitting in (.+) and (.+)\.$`)
	reActionGatherTitle  = regexp.MustCompile(`^Gather the entries of (.+)$`)
	reActionGatherDetail = regexp.MustCompile(`^(\d+) of its (\d+) (classes|packages) are used from outside; the most used, (.*), could front the others\.$`)
	reActionGatherEffort = regexp.MustCompile(`^(\d+) (classes|packages) exposed$`)
	reActionGatherGain   = regexp.MustCompile(`^(\d+) (entries?|entries|entry) become the API of (.+)$`)
	reActionInvertTitle  = regexp.MustCompile(`^Free the shared kernel from (.+)$`)
	reActionInvertDetail = regexp.MustCompile(`^The kernel references (.+) (\d+) times?: those references should be inverted or moved out\.$`)
	reActionInvertGain   = regexp.MustCompile(`^The kernel could change without (.+)$`)
	reGainFrees          = regexp.MustCompile(`^Frees (\d+) communities? from the cycle$`)
)

func localizeActionTitle(tr *i18n.Translator, text string) string {
	if m := reActionCutTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.cut.title", map[string]any{"from": m[1], "to": m[2]})
	}
	if m := reActionMoveTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.move.title", map[string]any{"from": m[1], "to": m[2]})
	}
	if m := reActionGatherTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.gather.title", map[string]any{"name": m[1]})
	}
	if m := reActionInvertTitle.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.invert.title", map[string]any{"name": m[1]})
	}
	return text
}

func localizeActionDetail(tr *i18n.Translator, text string) string {
	if m := reActionCutDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.cut.detail", map[string]any{"refs": m[1] + " 处引用", "carriers": zhCarriers(m[2])})
	}
	if m := reActionMoveDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.move.detail", map[string]any{"commits": m[1] + " 次提交", "a": m[2], "b": m[3]})
	}
	if m := reActionGatherDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.gather.detail", map[string]any{"exposed": m[1], "size": m[2], "unitWord": zhUnitWord(m[3]), "top": zhList(m[4])})
	}
	if m := reActionInvertDetail.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.invert.detail", map[string]any{"name": m[1], "times": m[2] + " 次"})
	}
	return text
}

func localizeActionEffort(tr *i18n.Translator, text string) string {
	if text == "1 file" {
		return tr.T("report.community.action.file_one")
	}
	if m := reActionGatherEffort.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.gather.effort", map[string]any{"n": m[1], "unitWord": zhUnitWord(m[2])})
	}
	return text
}

func localizeActionGain(tr *i18n.Translator, text string) string {
	switch text {
	case "The two would sit in one community":
		return tr.T("report.community.action.move.gain")
	case "Shortens the cycle":
		return tr.T("report.community.gain.shortens")
	case "Part of the way out of the cycle":
		return tr.T("report.community.gain.partial")
	}
	if m := reActionGatherGain.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.gather.gain", map[string]any{"entries": zhEntriesCount(m[1], m[2]), "name": m[3]})
	}
	if m := reActionInvertGain.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.action.invert.gain", map[string]any{"name": m[1]})
	}
	if m := reGainFrees.FindStringSubmatch(text); m != nil {
		return tr.T("report.community.gain.frees", map[string]any{"n": m[1]})
	}
	return text
}

func zhUnitWord(word string) string {
	if strings.HasPrefix(word, "package") {
		return "包"
	}
	return "类"
}

func zhSize(text string) string {
	re := regexp.MustCompile(`^(\d+) (classes are|class is|packages are|package is|classes|packages)$`)
	if m := re.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
		unit := "类"
		if strings.Contains(m[2], "package") {
			unit = "包"
		}
		return m[1] + " 个" + unit
	}
	return text
}

func zhList(text string) string {
	out := text
	reMore := regexp.MustCompile(`\b(\d+) more\b`)
	out = reMore.ReplaceAllString(out, "另有 $1 个")
	out = strings.ReplaceAll(out, ", and ", "、")
	out = strings.ReplaceAll(out, " and ", " 和 ")
	out = strings.ReplaceAll(out, ", ", "、")
	return out
}

func zhCountPhrase(text string) string {
	re := regexp.MustCompile(`^(\d+) (cycles?|cycle)$`)
	if m := re.FindStringSubmatch(text); m != nil {
		return m[1] + " 个循环"
	}
	return text
}

func zhDependencyCount(text string) string {
	re := regexp.MustCompile(`^(\d+) (dependencies|dependency)$`)
	if m := re.FindStringSubmatch(text); m != nil {
		return m[1] + " 处依赖"
	}
	return text
}

func zhEntriesCount(n, word string) string {
	return n + " 个入口"
}

func zhEntries(text string) string {
	re := regexp.MustCompile(`([^,()]+(?: [^,()]+)*) \(reached from (\d+) communities?\)`)
	out := re.ReplaceAllStringFunc(text, func(match string) string {
		m := re.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		return strings.TrimSpace(m[1]) + "（被 " + m[2] + " 个社区访问）"
	})
	// Also localize the unit count in the "N communities" part of a pluralized phrase.
	out = strings.ReplaceAll(out, " community)", " 个社区)")
	return zhList(out)
}

func zhCarriers(text string) string {
	// "A → B (2), C → D (1) and 3 more"
	return zhList(text)
}

var reOwnershipPart = regexp.MustCompile(`(\d+) from (one person|\d+ people) working on (\d+) (files|other files)`)

func zhOwnershipParts(tr *i18n.Translator, text string) string {
	out := reOwnershipPart.ReplaceAllStringFunc(text, func(match string) string {
		m := reOwnershipPart.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		people := m[2]
		if people == "one person" {
			people = tr.T("report.community.person.one")
		} else {
			n := strings.TrimSuffix(people, " people")
			people = tr.T("report.community.person.many", map[string]any{"n": n})
		}
		filesWord := tr.T("report.community.files.first")
		if m[4] == "other files" {
			filesWord = tr.T("report.community.files.other")
		}
		return tr.T("report.community.finding.ownership_part", map[string]any{
			"commits": m[1], "people": people, "files": m[3], "filesWord": filesWord,
		})
	})
	out = strings.ReplaceAll(out, ", and ", "、")
	out = strings.ReplaceAll(out, " and ", " 和 ")
	out = strings.ReplaceAll(out, ", ", "、")
	return out
}
