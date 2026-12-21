package report

import (
	"regexp"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

var (
	reMapEdgeTitle   = regexp.MustCompile(`<title>([^<]+) → ([^<]+): (\d+) references?( \(closes a cycle\))?</title>`)
	reMapSmallBlocks = regexp.MustCompile(`(\d+) smaller blocks? not drawn\.`)
	reMapSmallComms  = regexp.MustCompile(`(\d+) smaller communities not drawn; the table lists them\.`)
	reMapSmallComm1  = regexp.MustCompile(`(\d+) smaller community not drawn; the table lists them\.`)
	reMapOnlyCycle   = regexp.MustCompile(`Only the (\d+) strongest of (\d+) dependencies are drawn, plus the (\d+) closing a cycle\.`)
	reMapOnlyDeps    = regexp.MustCompile(`Only the (\d+) strongest of (\d+) dependencies are drawn\.`)
	reMapSharedMeta  = regexp.MustCompile(`(\d+) (classes|packages) used by (\d+) communities, (\d+)% of all dependencies lead here`)
	reMapUnits       = regexp.MustCompile(`(\d+) (classes|packages)`)
)

func communityMapSVGForLanguage(cm *analyzer.CommunityMetrics, tr *i18n.Translator) string {
	return localizeCommunityMapSVG(tr, communityMapSVG(cm))
}

func communityBlocksSVGForLanguage(cm *analyzer.CommunityMetrics, tr *i18n.Translator) string {
	return localizeCommunityMapSVG(tr, communityBlocksSVG(cm))
}

// localizeCommunityMapSVG translates the few visible strings embedded in the
// generated SVG (accessible label, standalone captions, notes and tooltips).
func localizeCommunityMapSVG(tr *i18n.Translator, svg string) string {
	if tr == nil || tr.Language() == i18n.DefaultLanguage || svg == "" {
		return svg
	}
	svg = strings.ReplaceAll(svg, "Map of the blocks of communities and their dependencies", "社区块及其依赖关系图")
	svg = strings.ReplaceAll(svg, "Map of the communities and their dependencies", "社区及其依赖关系图")
	svg = strings.ReplaceAll(svg, "Linked to no other community: they lean on the shared kernel alone, or on nothing", "与其他社区没有关联：它们只依赖共享内核，或什么都不依赖")
	svg = strings.ReplaceAll(svg, "Linked to no other block: they lean on the shared kernel alone, or on nothing", "与其他社区块没有关联：它们只依赖共享内核，或什么都不依赖")
	svg = strings.ReplaceAll(svg, "Linked to no other community", "与其他社区没有关联")
	svg = strings.ReplaceAll(svg, "Linked to no other block", "与其他社区块没有关联")
	svg = strings.ReplaceAll(svg, "other namespaces", "其他命名空间")
	svg = strings.ReplaceAll(svg, " (closes a cycle)", "（闭合循环）")
	svg = reMapEdgeTitle.ReplaceAllStringFunc(svg, func(match string) string {
		m := reMapEdgeTitle.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		cycle := ""
		if strings.TrimSpace(m[4]) != "" {
			cycle = "（闭合循环）"
		}
		return "<title>" + m[1] + " → " + m[2] + "：" + m[3] + " 处引用" + cycle + "</title>"
	})
	svg = reMapSharedMeta.ReplaceAllStringFunc(svg, func(match string) string {
		m := reMapSharedMeta.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		unit := "类"
		if m[2] == "packages" {
			unit = "包"
		}
		return m[1] + " 个" + unit + "被 " + m[3] + " 个社区使用，" + m[4] + "% 的依赖指向这里"
	})
	svg = reMapSmallBlocks.ReplaceAllString(svg, "另有 ${1} 个较小块未绘制。")
	svg = reMapSmallComms.ReplaceAllString(svg, "另有 ${1} 个较小社区未绘制；它们列在表格中。")
	svg = reMapSmallComm1.ReplaceAllString(svg, "另有 1 个较小社区未绘制；它列在表格中。")
	svg = reMapOnlyCycle.ReplaceAllString(svg, "仅绘制最强的 ${1} 条依赖（共 ${2} 条），以及 ${3} 条闭合循环的依赖。")
	svg = reMapOnlyDeps.ReplaceAllString(svg, "仅绘制最强的 ${1} 条依赖（共 ${2} 条）。")
	svg = reMapUnits.ReplaceAllStringFunc(svg, func(match string) string {
		m := reMapUnits.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		if m[2] == "packages" {
			return m[1] + " 个包"
		}
		return m[1] + " 个类"
	})
	return svg
}
