package report

import (
	"regexp"

	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

// ruleMessagePattern recognizes the English message templates the ruleset
// produces. Matching the template keeps the analysis layer independent from
// the report language while still giving the linters page translated prose.
var ruleMessagePatterns = []struct {
	re  *regexp.Regexp
	key string
}{
	{regexp.MustCompile(`^Afferent coupling too high: got (?P<got>\d+) \(max: (?P<max>\d+)\)$`), "report.rule.msg.afferent_coupling"},
	{regexp.MustCompile(`^Efferent coupling too high: got (?P<got>\d+) \(max: (?P<max>\d+)\)$`), "report.rule.msg.efferent_coupling"},
	{regexp.MustCompile(`^File may have circular dependencies \(instability: (?P<instability>[0-9.]+)\)$`), "report.rule.msg.circular"},
	{regexp.MustCompile(`^Class has LCOM4 of (?P<got>\d+), maximum allowed is (?P<max>\d+)$`), "report.rule.msg.lcom4"},
	{regexp.MustCompile(`^Too many dependencies cross between communities: (?P<share>[0-9.]+)% \(max: (?P<max>\d+)%\)$`), "report.rule.msg.community_cross_share"},
	{regexp.MustCompile(`^(?P<from>.+) depends on (?P<to>.+), which sits in another community$`), "report.rule.msg.cross_community_dependency"},
	{regexp.MustCompile(`^Forbidden coupling between (?P<file>.+) and (?P<name>.+)$`), "report.rule.msg.forbidden_coupling"},
	{regexp.MustCompile(`^Cyclomatic complexity too high: got (?P<got>\d+) \(max: (?P<max>\d+)\)$`), "report.rule.msg.cyclomatic"},
	{regexp.MustCompile(`^God class detected: (?P<loc>\d+) LOC, (?P<methods>\d+) methods, LCOM4 (?P<lcom4>\d+)$`), "report.rule.msg.god_class"},
	{regexp.MustCompile(`^Found (?P<flagged>\d+) exported I/O-related functions without context\.Context as first parameter out of (?P<checked>\d+) checked in (?P<file>.+)$`), "report.rule.msg.context_missing"},
	{regexp.MustCompile(`^Package '(?P<pkg>.+)' has (?P<count>\d+) files > (?P<max>\d+) in (?P<dir>.+)$`), "report.rule.msg.max_files_per_package"},
	{regexp.MustCompile(`^Found (?P<count>\d+) loop\(s\) appending to a slice with known bound; consider preallocating capacity with make\(T, 0, n\)$`), "report.rule.msg.slice_prealloc"},
	{regexp.MustCompile(`^Function/method name '(?P<name>.+)\(\)' contains package name '(?P<pkg>.+)'$`), "report.rule.msg.package_name_in_method"},
	{regexp.MustCompile(`^Avoid ignoring context: found (?P<flagged>\d+) use\(s\) of context\.Background/TODO in functions receiving context$`), "report.rule.msg.context_ignored"},
	{regexp.MustCompile(`^File too large: (?P<loc>\d+) LOC > (?P<max>\d+)$`), "report.rule.msg.max_file_size"},
	{regexp.MustCompile(`^Maintainability too low: got (?P<got>\d+) \(min: (?P<min>\d+)\)$`), "report.rule.msg.maintainability"},
	{regexp.MustCompile(`^Nesting depth (?P<got>\d+) > (?P<max>\d+)$`), "report.rule.msg.max_nesting"},
	{regexp.MustCompile(`^God test detected: (?P<file>.+) has fan-out (?P<fanout>\d+) \(max: (?P<max>\d+)\)$`), "report.rule.msg.god_test"},
	{regexp.MustCompile(`^Global test isolation score too low: got (?P<got>[0-9.]+) \(min: (?P<min>\d+)\)$`), "report.rule.msg.isolation"},
	{regexp.MustCompile(`^Critical orphan class: (?P<class>.+) \(weight: (?P<weight>[0-9.]+), max: (?P<max>[0-9.]+)\)$`), "report.rule.msg.orphan_critical"},
	{regexp.MustCompile(`^Logical lines of code too high : got (?P<got>\d+) \(max: (?P<max>\d+)\)$`), "report.rule.msg.lloc"},
	{regexp.MustCompile(`^Test traceability too low: got (?P<got>[0-9.]+)% \(min: (?P<min>\d+)%\)$`), "report.rule.msg.traceability"},
	{regexp.MustCompile(`^Class has (?P<got>\d+) methods, maximum allowed is (?P<max>\d+)$`), "report.rule.msg.max_methods_per_class"},
	{regexp.MustCompile(`^LOC too high in method (?P<method>.+)\(\): got (?P<got>\d+) \(max: (?P<max>\d+)\)$`), "report.rule.msg.loc_by_method"},
	{regexp.MustCompile(`^File has complexity of (?P<got>\d+), maximum nesting allowed is (?P<max>\d+)$`), "report.rule.msg.max_nested_blocks"},
	{regexp.MustCompile(`^Too many Lines of code \((?P<got>\d+) > (?P<max>\d+)\)$`), "report.rule.msg.loc"},
	{regexp.MustCompile(`^LLOC too high in method (?P<method>.+)\(\): got (?P<got>\d+) \(max: (?P<max>\d+)\)$`), "report.rule.msg.lloc_by_method"},
	{regexp.MustCompile(`^Method has (?P<got>\d+) parameters, maximum allowed is (?P<max>\d+)$`), "report.rule.msg.max_parameters"},
	{regexp.MustCompile(`^File has cyclomatic complexity of (?P<got>\d+), maximum allowed is (?P<max>\d+)$`), "report.rule.msg.max_switch_cases"},
	{regexp.MustCompile(`^Class has (?P<got>\d+) public methods, maximum allowed is (?P<max>\d+)$`), "report.rule.msg.max_public_methods"},
}

var communityCycleMessage = regexp.MustCompile(`^Communities depend on each other: (.*?)(; to cut: (.*))?$`)

// localizeRuleMessage translates a known ruleset message into the report
// language. Unknown messages (custom rules, future rules) stay untouched.
func localizeRuleMessage(tr *i18n.Translator, message string) string {
	if tr == nil || tr.Language() == i18n.DefaultLanguage || message == "" {
		return message
	}
	if m := communityCycleMessage.FindStringSubmatch(message); m != nil {
		out := tr.T("report.rule.msg.community_cycle", map[string]any{"cycle": m[1]})
		if m[3] != "" {
			out += tr.T("report.rule.msg.community_cycle_cut_suffix", map[string]any{"cuts": m[3]})
		}
		return out
	}
	for _, pattern := range ruleMessagePatterns {
		match := pattern.re.FindStringSubmatch(message)
		if match == nil {
			continue
		}
		params := make(map[string]any, len(match))
		for i, name := range pattern.re.SubexpNames() {
			if i > 0 && name != "" {
				params[name] = match[i]
			}
		}
		return tr.T(pattern.key, params)
	}
	return message
}
