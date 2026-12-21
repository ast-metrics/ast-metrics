package render

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

var (
	reArchAgainst     = regexp.MustCompile(`^(\d+) dependenc(?:y runs|ies run) against the layers\.$`)
	reArchRestsAll    = regexp.MustCompile(`^Everything rests on (.+)\.$`)
	reArchRestsSome   = regexp.MustCompile(`^(\d+) of the (\d+) others rest on (.+)\.$`)
	reArchAlone       = regexp.MustCompile(`^(.+) alone holds (\d+)% of the code\.$`)
	reArchImportsUp   = regexp.MustCompile(`^(.+) imports (.+), which is built on it\.$`)
	reArchStartsIn    = regexp.MustCompile(`^(\d+) of them start in (.+)\.$`)
	reArchHeaviest    = regexp.MustCompile(`^The heaviest is (.+) → (.+)\.$`)
	reArchLines       = regexp.MustCompile(`(\d+(?:\.\d+)?k?) lines`)
	reArchComponents  = regexp.MustCompile(`(\d+) components?`)
	reArchCaught      = regexp.MustCompile(`(\d+) caught in cycles`)
	reArchImportsMove = regexp.MustCompile(`(\d+) imports? to move`)
	reArchReach       = regexp.MustCompile(` · a change reaches ([\d.]+%) of the files`)
	reArchTitle       = regexp.MustCompile(`<title>([^<]*) — architecture</title>`)

	reArchWhyNothing      = regexp.MustCompile(`Nothing here depends on it\. It rests on all the others\.`)
	reArchWhyRestsCount   = regexp.MustCompile(`Nothing here depends on it\. It rests on (\d+) of the (\d+) others\.`)
	reArchWhyRestAll      = regexp.MustCompile(`All the others rest on it\. It depends on none of them\.`)
	reArchWhyRestSome     = regexp.MustCompile(`(\d+) of the (\d+) others rests? on it\. It depends on none of them\.`)
	reArchWhyCoreAllAll   = regexp.MustCompile(`All the others rest on it, and it rests on all the others\.`)
	reArchWhyCoreAllSome  = regexp.MustCompile(`All the others rest on it, and it rests on (\d+) of the (\d+) others\.`)
	reArchWhyCoreSomeAll  = regexp.MustCompile(`(\d+) of the (\d+) others rests? on it, and it rests on all the others\.`)
	reArchWhyCoreSomeSome = regexp.MustCompile(`(\d+) of the (\d+) others rests? on it, and it rests on (\d+) of the (\d+) others\.`)
	reArchWhyFeatAllAll   = regexp.MustCompile(`It rests on all the others; All the others rest on it\.`)
	reArchWhyFeatAllSome  = regexp.MustCompile(`It rests on all the others; (\d+) of the (\d+) others rests? on it\.`)
	reArchWhyFeatSomeAll  = regexp.MustCompile(`It rests on (\d+) of the (\d+) others; All the others rest on it\.`)
	reArchWhyFeatSomeSome = regexp.MustCompile(`It rests on (\d+) of the (\d+) others; (\d+) of the (\d+) others rests? on it\.`)
	reArchWithoutOne      = regexp.MustCompile(` That is without 1 dependency of its own that runs against the layers\.`)
	reArchWithoutMany     = regexp.MustCompile(` That is without (\d+) dependencies of its own that run against the layers\.`)

	reArchSmellCyclic   = regexp.MustCompile(`"text":"([^"]+) depend on each other in a cycle: none of them can be changed, tested or reused alone\."`)
	reArchSmellHub      = regexp.MustCompile(`"text":"([^"]+) is a hub: (\d+) components use it and it uses (\d+)\. Much of what happens in the project passes through it, so it is hard to change and hard to replace\."`)
	reArchSmellUnstable = regexp.MustCompile(`"text":"([^"]+) depends on ([^"]+?), which (?:changes|change) more easily than it does\. (\d+) components? rel(?:y|ies) on ([^"]+) and would feel it\."`)
	reArchSmellGod      = regexp.MustCompile(`"text":"([^"]+) holds (\d+)% of the code, far above the others: it is doing the work of several\."`)
	reArchSmellIface    = regexp.MustCompile(`"text":"([^"]+) is imported by (\d+) files, and (\d+) of them changed with it more than twice over the year: what it promises keeps moving\."`)
	reArchNoteRests     = regexp.MustCompile(`"note":"rests on ([^"]+)"`)
	reArchNoteUses      = regexp.MustCompile(`"note":"used by (\d+) · uses (\d+)"`)
	reArchNoteUsers     = regexp.MustCompile(`"note":"(\d+) users · (\d+) changed with it"`)
	reArchNotePercent   = regexp.MustCompile(`"note":"(\d+)% of the code"`)
	reArchLeftGenerated = regexp.MustCompile(`(\d[\d,]*) generated, vendored, build or migration(?: files?)?`)
	reArchLeftData      = regexp.MustCompile(`(\d[\d,]*) data or template(?: files?)?`)
	reArchLeftTests     = regexp.MustCompile(`(\d[\d,]*) test(?: files?)?`)
	reArchLeftSuffix    = regexp.MustCompile(` files? left out of the picture| left out of the picture`)
)

// localizeArchitectureStory translates the verdict sentences produced by story.
func localizeArchitectureStory(tr *i18n.Translator, lead, insight, meta string) (string, string, string) {
	if tr == nil || tr.Language() == i18n.DefaultLanguage {
		return lead, insight, meta
	}
	switch {
	case lead == "Nothing here imports anything else here.":
		lead = "此处没有任何组件导入其他组件。"
	case lead == "Every dependency points down.":
		lead = "所有依赖都指向下层。"
	default:
		if m := reArchAgainst.FindStringSubmatch(lead); m != nil {
			lead = m[1] + " 处依赖违背分层。"
		}
	}
	if m := reArchRestsAll.FindStringSubmatch(insight); m != nil {
		insight = fmt.Sprintf("所有组件都依赖 %s。", m[1])
	} else if m := reArchRestsSome.FindStringSubmatch(insight); m != nil {
		insight = fmt.Sprintf("其余 %s 个组件中有 %s 个依赖 %s。", m[2], m[1], m[3])
	} else if m := reArchAlone.FindStringSubmatch(insight); m != nil {
		insight = fmt.Sprintf("仅 %s 就占了 %s%% 的代码。", m[1], m[2])
	} else if m := reArchImportsUp.FindStringSubmatch(insight); m != nil {
		insight = fmt.Sprintf("%s 导入了建立在它之上的 %s。", m[1], m[2])
	} else if m := reArchStartsIn.FindStringSubmatch(insight); m != nil {
		insight = fmt.Sprintf("其中 %s 处来自 %s。", m[1], m[2])
	} else if m := reArchHeaviest.FindStringSubmatch(insight); m != nil {
		insight = fmt.Sprintf("最重的是 %s → %s。", m[1], m[2])
	}
	meta = reArchLines.ReplaceAllString(meta, "$1 行")
	meta = reArchComponents.ReplaceAllString(meta, "$1 个组件")
	meta = strings.ReplaceAll(meta, " · no cycle", " · 无循环")
	meta = reArchCaught.ReplaceAllString(meta, "$1 个组件陷入循环")
	meta = reArchImportsMove.ReplaceAllString(meta, "$1 处导入需调整")
	meta = reArchReach.ReplaceAllString(meta, " · 改动可影响 $1 的文件")
	return lead, insight, meta
}

type archReplacement struct{ old, new string }

// architectureHTMLReplacements covers the static chrome and the fragments the
// page script assembles. Only plain prose fragments are listed: identifiers,
// CSS classes and layout code stay untouched.
var architectureHTMLReplacements = []archReplacement{
	{`<html lang="en">`, `<html lang="zh-CN">`},
	{`— architecture`, `· 架构`},
	{`Copy the rules for your agent`, `复制面向编码助手的规则`},
	{`The bands and their debt, as instructions for a team or a coding agent. Paste them in CLAUDE.md or AGENTS.md.`, `将各层及其技术债整理为团队或编码助手可用的说明，可粘贴到 CLAUDE.md 或 AGENTS.md。`},
	{`Copied. Paste it in CLAUDE.md`, `已复制，请粘贴到 CLAUDE.md`},
	{`Copy the rules again and paste them over the old ones.`, `再次复制规则并覆盖旧文本。`},
	{`Read from the imports of the code on `, `从以下代码的导入关系读取：`},
	{`. A component is a directory, and its place is computed from what it imports and what imports it: nothing is inferred from names.`, `。组件对应一个目录，其层级由它导入什么以及什么导入它计算得出，绝不依据名称推断。`},
	{` Left out: `, ` 已排除：`},
	{`Open the map of the architecture and its history`, `打开架构图及其历史`},
	{`A component runs against the layers when it imports one that is built on top of it. The layers are computed from the imports, not from names.`, `当组件导入了建立在它之上的组件时，就形成了违背分层的依赖。分层由导入关系计算得出，而非依据名称。`},
	{`its own files`, `自身文件`},
	{`Could not load the architecture.`, `无法加载架构图。`},
	{`Nothing here imports anything else here.`, `此处没有任何组件导入其他组件。`},
	{`Every dependency points down.`, `所有依赖都指向下层。`},
	{` · no cycle`, ` · 无循环`},

	// Roles (kept consistent between ROLES and the data JSON so comparisons work).
	{`Entry point`, `入口`},
	{`Feature`, `功能`},
	{`Shared`, `共享`},
	{`Core`, `核心`},
	{`Foundations`, `基础层`},
	{`Foundation`, `基础`},
	{`On its own`, `独立`},
	{`Apart`, `独立`},
	{`Nothing imports them`, `没有任何组件导入它们`},
	{`They use more than they are used`, `它们依赖其他组件多于被依赖`},
	{`They are used more than they use`, `它们被依赖多于依赖其他组件`},
	{`Half of the rest, or more, is built on them`, `其余组件中至少一半建立在它们之上`},
	{`They import nothing here`, `它们不导入此处的任何组件`},
	{`Tied to nothing here`, `与此处其他组件没有关联`},

	// Habits read from imported libraries.
	{`calls an AI model`, `调用 AI 模型`},
	{`runs background jobs`, `运行后台任务`},
	{`calls other services`, `调用其他服务`},
	{`serves HTTP`, `提供 HTTP 服务`},
	{`stores data`, `存储数据`},
	{`draws the interface`, `绘制界面`},
	{`command-line tools`, `命令行工具`},
	{`exchanges messages`, `交换消息`},
	{`runs on cloud services`, `运行在云服务上`},
	{`handles security`, `处理安全`},
	{`reports metrics and errors`, `上报指标与错误`},
	{`parses code`, `解析代码`},
	{`takes payments`, `处理支付`},
	{`sends mail`, `发送邮件`},

	// Dimensions and fragments used by JS.
	{`n === 1 ? ' import' : ' imports'`, `n === 1 ? ' 处导入' : ' 处导入'`},
	{`(n.files > 1 ? n.files + ' files · ' : '')`, `(n.files > 1 ? n.files + ' 个文件 · ' : '')`},
	{`') + kilo(n.lines) + ' lines'`, `') + kilo(n.lines) + ' 行'`},
	{` of its dependencies runs`, ` 处依赖违背分层`},
	{` of its dependencies run`, ` 处依赖违背分层`},
	{"' against the layers'", "''"},
	{` against the layers</text>`, ` 处违背分层</text>`},
	{`/(\d+ imports against the layers)/`, `/(\d+ 处导入违背分层)/`},
	{`/(against the layers)/`, `/(违背分层)/`},
	{`What is above uses what is below`, `上方组件依赖下方组件`},
	{`red runs against it`, `红色表示违背分层`},
	{`width is code`, `宽度代表代码量`},
	{`What the map shows`, `地图显示内容`},
	{`Structure`, `结构`},
	{`Impact`, `影响范围`},
	{`Most changed`, `变更最频繁`},
	{`Who knows it`, `谁了解它`},
	{`Written with AI`, `AI 参与编写`},
	{`Duplicates`, `重复代码`},
	{`Problems`, `架构问题`},
	{`What is built on what: entry points at the top, foundations at the bottom. An import is expected to point down.`, `展示谁建立在谁之上：入口在顶部，基础在底部。导入通常应指向下方。`},
	{`How far a change spreads: the share of the code that depends on a component, directly or through others. Change a dark tile and that much can break.`, `展示改动的影响范围：直接或间接依赖某个组件的代码比例。修改颜色较深的方块可能影响相应比例的代码。`},
	{`How many commits touched each component over the last year. Dashed lines join components that change in the same commits though neither imports the other.`, `展示过去一年触及各组件的变化。虚线连接虽无导入关系但经常一起变更的组件。`},
	{`Share of the changes of the last year signed by one person. A dark tile rests on a single person: if they leave, nobody knows it.`, `过去一年中由单人完成的变更占比。颜色越深表示越依赖某一个人：一旦离开，相关知识无人掌握。`},
	{`Share of the commits of the last year that name a coding assistant as author or co-author. It is a floor: a commit that does not say so is not counted.`, `过去一年提交中署名编码助手为作者或共同作者的比例。这是一个下限：未注明的提交不会被计入。`},
	{`Share of the lines of a component that also exist elsewhere in the project. Dashed lines join the components that share copies.`, `组件中同时存在于项目其他位置的代码行占比。虚线连接共享重复代码的组件。`},
	{`Known architecture problems: components caught in a cycle, components everything goes through, stable code that depends on code that keeps changing, and components that do too much.`, `已知架构问题：陷入循环的组件、所有流量都要经过的组件、稳定代码依赖频繁变化的代码，以及承担过多职责的组件。`},
	{`darker spreads further`, `颜色越深影响范围越广`},
	{`darker changes more often · dashed lines change together without an import`, `颜色越深变更越频繁 · 虚线表示无导入关系但共同变更`},
	{`darker rests on one person`, `颜色越深越依赖单人`},
	{`darker was written more with an assistant`, `颜色越深表示编码助手参与越多`},
	{`darker holds more code that exists elsewhere too · dashed lines share copies`, `颜色越深重复代码越多 · 虚线表示共享重复代码`},
	{`darker carries more architecture smells`, `颜色越深架构问题越多`},
	{`What happened`, `发生了什么`},
	{`Pick a date, here or on the picture, to open the map of that day.`, `选择日期（可在此处或图上），打开当天的架构图。`},
	{`Show the whole story, `, `展开完整历程，还有 `},
	{` lines · `, ` 行 · `},
	{"['map', 'Map', '']", "['map', '架构图', '']"},
	{`"title":"Map"`, `"title":"架构图"`},
	{`The way out`, `演进路径`},
	{`How it got there`, `演变历程`},
	{`The way out</h2>`, `演进路径</h2>`},
	{`One step.`, `一步即可。`},
	{` steps, in the order that frees the most first.`, ` 步，按优先释放最多依赖的顺序排列。`},
	{` Point at one to see it on the map, click it to list its imports.`, ` 将鼠标悬停可在地图上高亮，点击可列出相关导入。`},
	{`stops importing `, `停止导入 `},
	{` to move`, ` 处需调整`},
	{` reach for code that is built on top of it. Move that code down, into `, ` 处引用了建立在它之上的代码。请将该代码下移，放入 `},
	{` or under it, or turn the dependency around, until none of them points up. Click the step to list them.`, ` 或其下层，或反转依赖，直到不再有向上的依赖。点击该步骤可列出具体导入。`},
	{` component leaves`, ` 个组件将脱离`},
	{` components leave`, ` 个组件将脱离`},
	{` the cycle they are caught in once this step is done.`, `当前陷入的循环。`},
	{`>frees `, `>释放 `},
	{` · every dependency points down`, ` · 所有依赖均指向下层`},
	{`Nothing to untangle`, `没有需要理清的依赖`},
	{`The layers hold.`, `各层关系正常。`},
	{`Give the rules to whoever writes the next change, and it stays so.`, `把规则交给下一次修改代码的人，架构即可保持。`},
	{`Where to start`, `从哪里开始`},
	{`Worth knowing`, `值得了解`},
	{`How to read it`, `如何阅读`},
	{`Pick a component to see why it sits there.`, `点击组件查看其定位依据。`},
	{`Close`, `关闭`},
	{`Look inside`, `查看内部`},
	{`What it does`, `它的作用`},
	{`Changes together with`, `共同变更对象`},
	{`What the others come for`, `其他组件访问的入口`},
	{`Uses`, `依赖`},
	{`Used by`, `被依赖`},
	{`against the layers · `, `违背分层 · `},
	{`no import · `, `无导入 · `},
	{` of its own, beside its subdirectories`, `（仅自身文件，不含子目录）`},
	{`A change here can reach `, `此处改动可影响 `},
	{` of the rest of the code.`, ` 的其余代码。`},
	{`It stands on `, `它建立在 `},
	{` lines of other components`, ` 行其他组件代码之上`},
	{` people`, ` 人`},
	{`Where the work happens`, `工作发生在哪里`},
	{`Commits over the last year.`, `过去一年的提交。`},
	{`Simplify these first`, `优先简化这些`},
	{`What exists twice`, `重复存在的代码`},
	{`Copied between`, `相互复制代码`},
	{`What to look at`, `需要关注什么`},
	{`Its shape`, `整体形态`},
	{`How far a change goes`, `改动影响多远`},
	{`of the rest`, `的其余代码`},
	{`Rules that fell behind`, `已落后的规则`},
	{`What it is told that is not there`, `规则中提到但不存在的内容`},
	{`How long it lasts`, `代码能保持多久`},
	{`When an assistant wrote`, `编码助手在哪里编写`},
	{`Change together, unsaid`, `共同变更但无导入关系`},
	{`Who knows it`, `谁了解它`},
	{`and the staff`, `与人员`},
	{`Not enough data`, `数据不足`},
	{`Every dependency points down.`, `所有依赖都指向下层。`},
	{`component is a`, `组件是一个`},
	{`Reworked`, `重写`},

	// Glossary and lens explanations.
	{`Code that was since removed`, `此后被移除的代码`},
	{`rewritten within two weeks`, `两周内被重写`},
	{`Propagation cost`, `传播成本`},
	{`The share of the files a change to one file can reach on average, through every chain of imports. MacCormack, Rusnak and Baldwin measure it to compare architectures: the lower, the cheaper a change.`, `单个文件改动平均可影响到的文件比例（沿全部导入链计算）。MacCormack、Rusnak 与 Baldwin 用它比较架构：比例越低，改动成本越低。`},
	{`Code that changes often and is complex. Tornhill ranks files by how often they change times how complex they are: the top of the list is where making the code simpler pays back the soonest. Complexity here is the cognitive complexity of the file`, `经常变更且复杂的代码。Tornhill 按变更频率乘以复杂度对文件排序：排在前面的是最值得优先简化的代码。此处复杂度指文件`},
	{`\'s functions, added up.`, ` 中各个函数的认知复杂度之和。`},
	{`change coupling`, `变更耦合`},
	{`coding assistant`, `编码助手`},
	{`Claude, Copilot, Cursor, Codex and their kind, named as the author of a commit, as a co-author, or by the line they sign their messages with. A commit written with one that does not say so cannot be told: read every number here as a floor.`, `指 Claude、Copilot、Cursor、Codex 等编码助手，它们可能出现在提交作者、共同作者或消息签名中。未注明由助手参与的提交无法识别，因此这里的数字应视为下限。`},
	{`<p>Code written fast is read less. Look at these with the `, `<p>快速写出的代码往往阅读不足。请结合以下视角查看：`},
	{`CLAUDE.md, AGENTS.md, GEMINI.md, the rules of Cursor, Windsurf and Copilot. A path counts when it is written as code, starts in the project, and is neither there nor ignored by git.`, `CLAUDE.md、AGENTS.md、GEMINI.md，以及 Cursor、Windsurf、Copilot 的规则文件。路径以代码形式书写、位于项目内，且既不存在也未被 git 忽略时才会被计入。`},
	{`Six lines or more that say the same in two places, once blank lines, comments, imports and layout are set aside. Clone detectors call it a code clone. A fix made in one copy has to be made in the others, and nothing says where they are.`, `排除空行、注释、导入和排版后，在两个位置表达相同含义的六行及以上代码。克隆检测工具称之为代码克隆。修复其中一份就必须同步修复其他副本，却没有任何信息指出副本的位置。`},
	{`Depend on each other`, `相互依赖`},
	{`Components that import each other, directly or through others. Arcan calls it a cyclic dependency.`, `相互导入的组件，可能直接或经由其他组件形成循环。Arcan 称之为循环依赖。`},
	{`cyclic dependency`, `循环依赖`},
	{`Everything passes through`, `所有流量都经过`},
	{`A component with many users and many dependencies of its own, in balance. Arcan calls it a hub-like dependency: more users and more dependencies than the median component.`, `使用方和自身依赖都很多且数量均衡的组件。Arcan 称之为枢纽型依赖：使用方和依赖数量都超过中位组件。`},
	{`hub-like dependency`, `枢纽型依赖`},
	{`Rest on something that moves`, `依赖频繁变动者`},
	{`unstable dependency`, `不稳定依赖`},
	{`Do too much`, `职责过多`},
	{`A component far larger than the others of the project. Arcan calls it a god component.`, `规模远超项目其他组件的组件。Arcan 称之为上帝组件。`},
	{`god component`, `上帝组件`},
	{`Promise what keeps changing`, `承诺不断变化`},
	{`A file more than 10 others import, more than 10 of which changed with it more than twice over the year. Mo, Cai and Kazman call it an unstable interface: among their anti-patterns, one of the two most tied to bugs.`, `被超过 10 个其他文件导入，且其中超过 10 个在这一年中与其共同变更超过两次。Mo、Cai 与 Kazman 称之为不稳定接口：在其反模式中与缺陷关联最强。`},
	{`unstable interface`, `不稳定接口`},
	{`architecture smells`, `架构问题`},
	{`architecture smell`, `架构问题`},
	{`A shape of the dependencies that research ties to code that is costly to change. They are searched for under the names and with the thresholds of the papers that define them.`, `研究认为会导致代码难以变更的依赖形态。检测时采用定义这些形态的论文中的名称与阈值。`},
	{`knowledge island`, `知识孤岛`},
	{`Code one person wrote almost alone. Its bus factor is one: if that person leaves, what they know of it leaves with them.`, `几乎由一个人单独编写的代码。其巴士因子为 1：一旦该成员离开，相关知识也会随之流失。`},
	{`one person made all its commits`, `所有提交均由单人完成`},
	{`one person made `, `单人完成了 `},
	{`: what there is to know before changing it.`, `：修改前需要了解的内容。`},
	{`The others import `, `其他组件导入了 `},
	{` over the last year, by `, ` 次提交，来自 `},
	{` lines written over the year were `, ` 行代码在一年内被 `},
	{` lines written here over the year were rewritten within two weeks.`, ` 行代码在一年内于两周内被重写。`},
	{`The largest group of files that all depend on each other holds `, `相互依赖的最大文件组包含 `},
	{`: too few to weigh on the rest. `, `：规模太小，对整体影响有限。`},
	{`No two files depend on each other: a change flows one way, down. `, `没有文件相互依赖：改动单向向下流动。`},
	{`The shape is `, `整体形态为 `},
	{` files all depend on each other, directly or not: `, ` 个文件直接或间接相互依赖：`},
	{`The largest group of files that all reach each other through their imports. Around it: `, `通过导入关系相互可达的最大文件组。围绕它的是：`},
	{` shared files the core depends on, `, ` 个核心依赖的共享文件，`},
	{` control files that depend on the core, and `, ` 个依赖核心的控制文件，以及`},
	{` periphery files tied to neither.`, ` 个与两者都无关联的外围文件。`},
	{`, mostly in `, `，主要集中在 `},
	{`. The shape is `, `。整体形态为 `},
	{`Several groups of files that all depend on each other, none much larger than the next.`, `存在多个相互依赖的文件组，规模彼此接近。`},
	{` against the layers">`, ` 处违背分层">`},
	{`A line a commit wrote and another removed or changed less than 14 days later. GitClear calls it churn, and reads in it code that was not right the first time. A line that is moved or indented is not counted, nor one that says nothing (a brace, a comment), nor what was written in the last two weeks. A pull request squashed on merge hides what was rewritten inside it: read the number as a floor.`, `某次提交写入、又在 14 天内被删除或修改的代码行。GitClear 称之为代码搅动（churn），认为它反映了首次编写时不够正确的代码。仅移动或缩进的行不计入，无实际含义的行（括号、注释）不计入，最近两周内写入的也不计入。合并时被压缩的拉取请求会隐藏其中的重写内容，因此请将此数字视为下限。`},
	{` After MacCormack, Rusnak and Baldwin, Hidden 结构 (2012).`, ` ——参考 MacCormack、Rusnak 与 Baldwin 的《Hidden Structure》（2012）。`},
	{` lines written here over the year were 两周内被重写。`, ` 行代码在一年内于两周内被重写。`},
	{` lines written here over the year were 两周内被重写.`, ` 行代码在一年内于两周内被重写。`},
	{`one step`, `一步`},
	{` commits`, ` 次提交`},
	{` commit`, ` 次提交`},
}

var archHTMLPatterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`^<title>[^<]* — architecture</title>`), ``},
	{regexp.MustCompile(`(\d+) dependenc(?:y runs|ies run) against the layers\.`), `$1 处依赖违背分层。`},
	{regexp.MustCompile(`(\d+) of the rest`), `$1 / 其余组件`},
}

func localizeArchitectureHTML(tr *i18n.Translator, out string) string {
	if tr == nil || tr.Language() == i18n.DefaultLanguage {
		return out
	}
	for _, r := range architectureHTMLReplacements {
		out = strings.ReplaceAll(out, r.old, r.new)
	}
	if loc := reArchTitle.FindStringSubmatch(out); loc != nil {
		out = strings.Replace(out, loc[0], "<title>"+loc[1]+" · 架构</title>", 1)
	}
	// Role explanations (why a component sits in its band).
	out = strings.ReplaceAll(out, "It imports nothing here, and nothing here imports it.", "它不导入此处的任何组件，也没有任何组件导入它。")
	out = reArchWhyNothing.ReplaceAllString(out, "此处没有组件依赖它。它依赖其余所有组件。")
	out = reArchWhyRestsCount.ReplaceAllString(out, "此处没有组件依赖它。它依赖其余 ${2} 个组件中的 ${1} 个。")
	out = reArchWhyRestAll.ReplaceAllString(out, "其余所有组件都依赖它，而它不依赖其中任何一个。")
	out = reArchWhyRestSome.ReplaceAllString(out, "其余 ${2} 个组件中有 ${1} 个依赖它，而它不依赖其中任何一个。")
	out = reArchWhyCoreAllAll.ReplaceAllString(out, "其余所有组件都依赖它，它也依赖其余所有组件。")
	out = reArchWhyCoreAllSome.ReplaceAllString(out, "其余所有组件都依赖它，它依赖其余 ${2} 个组件中的 ${1} 个。")
	out = reArchWhyCoreSomeAll.ReplaceAllString(out, "其余 ${2} 个组件中有 ${1} 个依赖它，它依赖其余所有组件。")
	out = reArchWhyCoreSomeSome.ReplaceAllString(out, "其余 ${2} 个组件中有 ${1} 个依赖它，它依赖其余 ${4} 个组件中的 ${3} 个。")
	out = reArchWhyFeatAllAll.ReplaceAllString(out, "它依赖其余所有组件；其余所有组件也依赖它。")
	out = reArchWhyFeatAllSome.ReplaceAllString(out, "它依赖其余所有组件；其余 ${2} 个组件中有 ${1} 个依赖它。")
	out = reArchWhyFeatSomeAll.ReplaceAllString(out, "它依赖其余 ${2} 个组件中的 ${1} 个；其余所有组件都依赖它。")
	out = reArchWhyFeatSomeSome.ReplaceAllString(out, "它依赖其余 ${2} 个组件中的 ${1} 个；其余 ${4} 个组件中有 ${3} 个依赖它。")
	out = reArchWithoutOne.ReplaceAllString(out, "（不计入 1 个自身违背分层的依赖。）")
	out = reArchWithoutMany.ReplaceAllString(out, "（不计入 ${1} 个自身违背分层的依赖。）")

	// Architecture smells and their short notes.
	out = reArchSmellCyclic.ReplaceAllString(out, "\"text\":\"${1} 相互形成循环依赖：其中任何一个都无法单独修改、测试或复用。\"")
	out = reArchSmellHub.ReplaceAllString(out, "\"text\":\"${1} 是一个枢纽：有 ${2} 个组件使用它，而它依赖 ${3} 个组件。项目中的大量逻辑都经过它，因此难以修改也难以替换。\"")
	out = reArchSmellUnstable.ReplaceAllString(out, "\"text\":\"${1} 依赖 ${2}，而 ${2} 比它更容易变更。${4} 个组件依赖 ${5}，都会受到影响。\"")
	out = reArchSmellGod.ReplaceAllString(out, "\"text\":\"${1} 占代码的 ${2}%，远超其他组件：它承担了多个组件的职责。\"")
	out = reArchSmellIface.ReplaceAllString(out, "\"text\":\"${1} 被 ${2} 个文件导入，其中 ${3} 个在这一年中与其共同变更超过两次：它的承诺不断变化。\"")
	out = reArchNoteRests.ReplaceAllString(out, "\"note\":\"依赖 ${1}\"")
	out = reArchNoteUses.ReplaceAllString(out, "\"note\":\"被 ${1} 个组件使用 · 依赖 ${2} 个组件\"")
	out = reArchNoteUsers.ReplaceAllString(out, "\"note\":\"${1} 个使用者 · 其中 ${2} 个与其共同变更\"")
	out = reArchNotePercent.ReplaceAllString(out, "\"note\":\"${1}% 的代码\"")

	// Files left out of the picture.
	out = reArchLeftGenerated.ReplaceAllString(out, "${1} 个生成/第三方/构建或迁移文件")
	out = reArchLeftData.ReplaceAllString(out, "${1} 个数据或模板文件")
	out = reArchLeftTests.ReplaceAllString(out, "${1} 个测试文件")
	out = reArchLeftSuffix.ReplaceAllString(out, " 未显示")

	// Generic counts and verdict fragments run last so they do not hide the
	// English wording the patterns above still need to recognize.
	out = reArchLines.ReplaceAllString(out, "$1 行")
	out = reArchComponents.ReplaceAllString(out, "$1 个组件")
	out = reArchCaught.ReplaceAllString(out, "$1 个组件陷入循环")
	out = reArchImportsMove.ReplaceAllString(out, "$1 处导入需调整")
	out = reArchReach.ReplaceAllString(out, " · 改动可影响 $1 的文件")
	return out
}
