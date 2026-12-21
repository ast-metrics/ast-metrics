# AST Metrics 报告中文化方案

> 状态：已按本方案落地基础设施、终端摘要、Markdown 与 HTML 报告主体；部分动态分析文案（社区结论、规则消息、架构渲染文本）与可选范围仍可在后续迭代中继续扩展。
> 说明：本方案在仓库原有草稿基础上，按当前代码核对并补充了终端显示宽度、模板并发、英文正则依赖、字体与布局等细节。

## 一、现状结论

项目目前没有任何国际化机制：没有 `i18n`、`locale`、`language` 相关代码，CLI 没有语言参数，`Configuration` 中也没有语言字段。报告文案全部硬编码为英文，分布在以下位置：

1. **HTML 报告（最大头）**
   - 生成器：`internal/report/html_report_generator.go`，通过 pongo2 渲染 `//go:embed templates/*` 内嵌模板。
   - 模板：`internal/report/templates/html/` 下 **28 个页面模板 + 4 个 partial**，约 1.2 万行；`layout.html` 通过 `{% block %}` 被各页面继承。
   - 页面按 scope 并行渲染（`generatePages` 每个模板/scope 一个 goroutine），pongo2 filter 是进程级全局注册（`htmlFiltersOnce`）。
   - 大量文案不仅写在 HTML 中，还出现在内嵌 JS 动态拼句里，例如 `classes.html` 的 `verdictLead`/`insightOf`、`dependencies.html`、`communities.html`、`classification.html`、`busfactor.html`、`trends.html`、`compare.html`、`linters.html` 等。
   - `layout.html` 与架构页面固定 `<html lang="en">`；字体只加载 Inter / JetBrains Mono，没有中文回退字体。
2. **Markdown 报告**
   - `internal/report/markdown_report_generator.go` + `templates/markdown/index.md`，标题、表头、帮助说明、空状态全部写死在模板中。
3. **终端摘要报告**
   - `internal/report/summary_report_generator.go`，区块标题、指标标签、结论文本、`pluralS` 拼接都在 Go 代码里。
   - 对齐使用 `fmt.Fprintf("  %-34s %s\n", ...)`；中文字符为双宽显示，直接用 rune 宽度会错位，需要按终端显示宽度补齐（可复用已有依赖 `lipgloss.Width`）。
4. **Go 动态生成的报告正文**
   - 重构建议：`internal/analyzer/risk_analyzer.go` 的 `Suggestion.Summary` / `Why` / `DetailedExplanation`。
   - 风险检测：`internal/analyzer/risk/*.go` 的 `Title` / `Details`。
   - 社区结论、发现、issue 标签：`internal/analyzer/community_aggregator.go`、`internal/analyzer/community_actions.go`、`internal/report/community_verdict.go`、`community_layers.go`、`community_map.go`。
   - 测试质量标签：`internal/analyzer/testquality_aggregator.go` 的 `IsolationLabel`。
   - 规则校验文案：`internal/analyzer/ruleset/rule_*.go` 的 `Description()` / `Message`。
   - 分类展示描述：`internal/analyzer/classifier/families.go`、`labels.go`。
   - 架构页面与历史：`internal/architecture/render/*.go`、`internal/architecture/render/page.html`、`internal/architecture/history/*`、`check.go`、`drift.go`。
   - 生成文件说明：`GeneratedReport.Description`；`buildScopes` 的 `"All languages"` 展示标签。
5. **机器格式**
   - JSON / OpenMetrics 以字段名、指标名、ID 为主，不应翻译。
   - 但 JSON 报告包含 `Communities` 导出对象，其中 `verdict`、`findings`、`actions` 等是自然语言文本；MCP 概览（`internal/mcp/tools_overview.go`）也复用 `Suggestions` 与 `CommunitiesExport` 的自由文本。
   - SARIF 的 `ruleId`、路径、指纹应保持不变；`message.text`、`shortDescription` 属于人读文案，可翻译。
6. **已有测试大量断言英文原文**
   - 如 `summary_report_generator_test.go`、`community_verdict_test.go`、`communities_page_test.go`、`sarif_report_generator_test.go` 及 ruleset 各测试。默认英文输出必须逐字不变。

### 术语基准

- 报告中文化统一采用 `docs/i18n/指标中英文对照.md` 的译法，本方案与后续 catalog 均以此为准。
- 对齐后的关键术语：Maintainability Index = 可维护性指数、Maintainability = 可维护性、Cyclomatic Complexity = 圈复杂度、Complexity = 复杂度、Coupling = 耦合度、Cohesion = 内聚性、Instability = 不稳定性、Lines of Code = 代码行数、Dependency Cycles = 循环依赖、Code Churn = 代码变更频率、Bug Probability = 缺陷概率、Technical Debt = 技术债务、Hotspots = 重点治理区域、Bus Factor = 人员单点风险、Test Quality = 测试质量。
- 方案中用到的报告与界面术语已同步收录到 `docs/i18n/指标中英文对照.md` 的“报告与界面术语”表；后续新增术语须先补入该表再写入 catalog。

## 二、推荐方案：轻量内置 i18n + 显式语言开关

不建议复制一套中文模板，也不建议直接把英文替换成中文：模板有 32 个文件且大量文案藏在 JS 和 Go 拼接句里，硬改会破坏英文默认、导致大量测试失败，并让后续合并上游非常痛苦。也不建议引入重型 i18n 框架。推荐在仓库内做一层很薄的国际化。

### 1. 语言开关

- `Configuration` 增加顶层字段：

  ```yaml
  language: zh-CN   # 默认 en
  ```

- CLI 增加持久参数 `--lang`（同时接受 `--language` 别名）。优先级：**CLI > 配置文件 > 默认 `en`**。
- 归一化别名：`zh` / `zh-CN` / `zh_CN` / `zh-Hans` → `zh-CN`；`en` / `en-US` → `en`。
- 默认保持英文，不自动跟随系统 locale，保证 CI 输出确定、现有测试不受影响。
- 非法语言值：给出明确警告并回退英文，不阻断分析（如希望直接报错，可在实施前确认）。
- 同步更新 `CreateDefaultFile()` 生成的示例配置、`.ast-metrics.dist.yaml` 注释和 README / docs。

### 2. 新建 `internal/i18n` 轻量包

不引入新依赖，使用标准库 `encoding/json` + `//go:embed` 加载语言目录：

```text
internal/i18n/
  i18n.go
  locales/en.json
  locales/zh-CN.json
```

- `Bundle`：启动时只读加载所有 catalog。
- `Translator`：每次运行按语言创建，只读、并发安全；**不使用 package 级全局语言状态**（HTML 页面是并行渲染的）。
- 建议 API：
  - `T("key", args...)`：按 key 查找并替换命名占位符（建议 `{name}`），适应中英文语序差异。
  - `N("key", n, args...)`：英文支持 `one/other` 复数，中文统一取 `other`。
  - `List(items)`：按语言连接列表，避免在代码里硬拼 `", and "`。
  - 缺失 key 时回退英文 → 回退 key，并记录一次告警，保证报告仍可生成。
- key 使用语义化命名空间，例如：
  - `report.summary.*`、`report.markdown.*`
  - `report.html.nav.*`、`report.html.index.*`、`report.html.classes.*`、`report.html.deps.*`
  - `report.analysis.suggestion.*`、`report.analysis.community.*`、`report.analysis.rule.*`
  - `report.architecture.*`
- `en.json` 的文案必须与当前英文**逐字一致**，现有英文测试无需改写。

### 3. 把翻译器注入各报告生成器

- `Configuration` 增加 `Language` 字段；配置加载后解析出 `Translator`，传入 `ReportersFactory`、`SummaryReportGenerator`、`HtmlReportGenerator`、`MarkdownReportGenerator`，以及需要生成文案的分析/架构/渲染入口。
- pongo2 模板：通过每次渲染的 context 注入 `tr` 函数与 `lang` 等变量（pongo2 v5 支持调用 context 中的函数，且按渲染隔离，不需要全局 filter）。模板中改为 `{{ tr("report.html.nav.overview") }}` 一类写法。
- 不按语言复制模板，仍维护一套模板 + 多个语言 catalog，避免 32 个模板膨胀成多份。
- HTML 内嵌 JS 的英文：由 Go 注入前端词典与 `t(key, params)` 等辅助函数，例如：

  ```html
  <script>window.__AST_I18N__ = { lang: "zh-CN", messages: {...} };</script>
  ```

  注意处理 `<` / `</script>` 转义。不要试图用 pongo2 解析脚本里的字符串。
- Go 动态整句：改为消息 key + 命名参数，不要拼接零散词组；中文语序、列表连接、复数、标点交给整句模板与 i18n 包处理。
- 不翻译内部标识：`scopeKind`、`scopeSuffix`、`currentLanguage` 的 `"All"` 哨兵、文件名/slug、语言名、规则 ID（如 `max_cyclomatic`）、issue kind（如 `cycle`）、分类 label key（如 `component:interface:controller`）、`community_footprint` pair verdict 常量、CSS/JS 参数、JSON 字段名、OpenMetrics 指标名。只翻译展示用的 `Label`、标题、描述等。
- 架构页面：`internal/architecture/architecture.go` 生成 `report.HTML` 和文本输出，需要把 `Translator` 传入 `render` / `history` 相关函数。

### 4. 分阶段落地

**阶段 0：术语与规范**

- 术语以 `docs/i18n/指标中英文对照.md` 为唯一基准（Bus Factor 统一为“人员单点风险”，Hotspots 统一为“重点治理区域”等）；新增术语先补入术语表再使用。
- 确定 key 命名规范、占位符规范、复数与列表连接规则。

**阶段 1：基础设施 + 最小闭环**

- 新增 `internal/i18n`、配置字段、`--lang` 参数。
- 先接入终端摘要、`GeneratedReport.Description`、`buildScopes` 展示标签。
- 摘要行对齐改用显示宽度计算。
- 单元测试：语言归一化、占位符、缺失回退、复数、列表连接、配置优先级。
- 验收：`go test ./...` 通过；`--lang en` 与改前逐字一致；`--lang zh-CN` 摘要为中文且列对齐。

**阶段 2：Markdown 报告**

- 翻译 `templates/markdown/index.md`：标题、表头、帮助说明、空状态、行内说明。
- 保持表格结构、链接和字段值不变。

**阶段 3：HTML 公共壳层 + 首页**

- `layout.html`（导航、tooltip、移动端按钮、aria 文本、`<html lang="{{ lang }}">`）、`partials/language_tabs.html`、`partials/suggestions.html`、首页 `index.html`。
- 建立 `window.__AST_I18N__` 与前端 `t()` 等辅助函数。
- 字体栈加入中文回退（如 `'Noto Sans SC', 'PingFang SC', 'Microsoft YaHei'`），无需额外网络字体；检查中文下 `uppercase` / `letter-spacing` 样式。
- 校验页面文件名、链接和 scope 后缀与英文版一致。

**阶段 4：HTML 其余页面分批**

- 第一批：`explorer.html`、`classes.html`、`metrics.html`、`testquality.html`。
- 第二批：`dependencies.html`、`communities.html`、`classification.html`、`architecture.html`、`trends.html`、`compare.html`。
- 第三批：`risks.html`、`linters.html`、`busfactor.html`、图表组件模板和 partials。
- 每批同时处理静态文案、tooltip、表头、空状态、内嵌 JS 动态句子；带 `<strong>` 的句子区分 `x-text` 与 `x-html`，参数默认转义。

**阶段 5：Go 动态文案**

- 风险检测器的 `Title` / `Details`。
- 重构建议 `Suggestion` 的 `Summary` / `Why` / `DetailedExplanation`。
- 社区结论、发现、issue 标签和 tooltip；注意 `community_verdict.go` 的 `verdictLinks` 正则以英文 `and N more` 匹配，翻译前必须改为与语言无关的实现。
- 测试质量 `IsolationLabel`（展示文案与内部稳定 ID 分离）。
- 分类 family 描述与各 label 展示说明（保留模型 label key 不变）。
- 规则校验消息与描述（影响 lint 输出、linters 页面、SARIF 消息；规则 ID 不变）。
- 架构渲染文本与历史文本（`render/*`、`history/*`、`page.html`）。
- 趋势/对比页面中由 Go 生成的标签。
- 验收：英文测试不变；中文报告中无英文整句残留；`verdictLinks` 等依赖文案的逻辑在中文下正常。

**阶段 6：可选范围**

- `review` 命令、`lint` / `architecture` 终端输出、TUI / welcome 界面、MCP 输出、SARIF 人读消息。
- 这些不属于 HTML / Markdown / 终端摘要报告正文，可按需要单独决定是否纳入。

## 三、需要特别处理的坑

1. **英文兼容**：大量测试断言现有英文输出；`en.json` 必须与当前英文逐字一致，否则需同步改写测试。
2. **并发安全**：HTML 页面并行生成，翻译器和文案表必须只读；不要用 package 级全局语言变量。
3. **HTML 转义**：翻译文本进入 HTML 时要保持自动转义策略；`data-tip`、`aria-label`、`placeholder`、JS 字符串分别处理；注入 JSON 时转义 `</script>`。
4. **内部 key 和展示文案分离**：模板中按 `scopeKind`、`currentLanguage`、`page`、issue kind 判断的地方，不能把判断条件翻译掉；分类 label key、规则 ID、`"All"` 哨兵等保持英文。
5. **中英文语序和标点**：列表拼接、复数、标点不要零散翻译；整句走 catalog，由 i18n 包处理列表连接。
6. **终端显示宽度**：`summary_report_generator.go` 的 `%-34s` 对中文双宽字符会错位，需按显示宽度补齐。
7. **正则依赖英文文案**：`community_verdict.go` 的 `andMore = regexp.MustCompile(\`\b(and \d+ more)\b\`)` 必须重构，不能只替换文案。
8. **HTML 视觉布局**：中文字体回退、`lang` 属性、小字号/大写/字距样式、按钮与标签宽度、长句子截断需要检查和截图验收。
9. **机器格式边界**：JSON 字段名、OpenMetrics 指标名、SARIF `ruleId`/路径/指纹不变；是否让 JSON `communities` 自由文本及 MCP 输出跟随语言，需要明确决策（见下）。若要求这些出口永远英文，需要把分析结果中的文案改为结构化 key+参数、在展示层再渲染，工作量更大。
10. **术语一致性**：先统一术语表再批量翻译，避免同一概念在不同页面出现不同译名。

## 四、测试与验收建议

- `internal/i18n` 单元测试：语言归一化、占位符替换、缺失回退、复数、列表连接、并发读取。
- catalog 一致性测试：`en.json` 与 `zh-CN.json` key 集合一致、占位符集合一致、无空翻译。
- 模板覆盖检查：静态扫描模板/JS/Go 中使用的 key 均存在于 catalog；渲染中文报告时不会泄漏 key 或 `undefined`。
- 冒烟测试：中文终端摘要、Markdown、HTML 均能生成；`lang="zh-CN"`；HTML 文件列表与链接与英文版一致。
- 并发测试：`go test -race ./internal/report/...`。
- 英文回归：现有全部测试通过，英文输出逐字不变。
- 人工检查关键页面的字体、换行、截断和图表文案。

## 五、需要确认的几个点

1. **语言策略**：英文默认 + `language: zh-CN` 可选（推荐），还是中文直接作为默认？
2. **范围**：只覆盖 HTML / Markdown / 终端摘要报告，还是把 `review`、`lint`、`architecture` 命令输出、TUI、MCP、SARIF 人读消息也一起中文化？
3. **机器格式自由文本**：JSON `communities` 等自然语言字段及 SARIF 消息/描述是否跟随语言？推荐字段名、ID、指标名不变，仅人读消息跟随语言；如要求 JSON/MCP 永远英文，需采用结构化文案方案。
4. **实现方式**：使用零新依赖的内置 `internal/i18n`（推荐），还是引入 `go-i18n` 等库？
5. **开关形式**：`language` 配置 + `--lang` 是否够用，是否需要环境变量或自动检测系统语言？
6. **术语基准**：已统一采用 `docs/i18n/指标中英文对照.md`；如有想调整的译法（例如 Bus Factor、Hotspots），请在实现前提出。
