{{ tr("report.markdown.title") }}

## {{ tr("report.markdown.overview") }}

{% set mi="🔴" -%}
{%- if projectAggregated.Combined.MaintainabilityIndex.Avg > 84 -%}
    {% set mi="🟢" %}
{%- elif projectAggregated.Combined.MaintainabilityIndex.Avg > 64 -%}
    {% set mi="🟡" -%}
{%- endif -%}

> {{ tr("report.markdown.mi_prefix") }}{{ mi }} {{ projectAggregated.Combined.MaintainabilityIndex.Avg|floatformat:0 }}

| {{ tr("report.markdown.col.language") }} | {{ tr("report.markdown.col.loc") }} | {{ tr("report.markdown.col.maintainability") }} | {{ tr("report.markdown.col.complexity_per_method") }} | {{ tr("report.markdown.col.avg_lines_per_method") }} |
| --- | --- | --- | --- | --- |
{% for languageName,language in projectAggregated.ByProgrammingLanguage -%}
{%- set mi="🔴" -%}
{%- if language.MaintainabilityIndex.Avg > 84 -%}
    {% set mi="🟢" %}
{%- elif language.MaintainabilityIndex.Avg > 64 -%}
    {% set mi="🟡" -%}
{%- endif -%}
| **{{ languageName }}** | {{ language.Loc.Sum|stringifyNumber }} | {{ mi }} {{ language.MaintainabilityIndex.Avg | floatformat:0 }} | {{ language.CyclomaticComplexityPerMethod.Avg | floatformat:2 }} | {{ language.LocPerMethod.Avg | floatformat:0 }} |
{%- endfor %}

> 💡 {{ tr("report.markdown.help.title") }}
>
> - {{ tr("report.markdown.help.loc") }}
> - {{ tr("report.markdown.help.complexity") }}
> - {{ tr("report.markdown.help.avg_lines") }}
> - {{ tr("report.markdown.help.maintainability") }}

## {{ tr("report.markdown.refactoring.title") }}

{{ tr("report.markdown.refactoring.description") }}

| {{ tr("report.markdown.col.file") }} | {{ tr("report.markdown.col.risk") }} | {{ tr("report.markdown.col.maintainability") }} | {{ tr("report.markdown.col.commits") }} |
| --- | --- | --- | --- |
{%- set files = projectAggregated.Combined.ConcernedFiles|refactoringCandidates -%}
{%- if files|length == 0 -%}
| {{ tr("report.markdown.refactoring.empty") }} |
{%- else -%}
    {%- for file in files %}
| {{ file.Path }} | {{ file.Stmts.Analyze.Risk.Score|floatformat:2 }} | {% if file.Stmts.Analyze.Maintainability %}{{ file.Stmts.Analyze.Maintainability.MaintainabilityIndex|floatformat:0 }}{% else %}-{% endif %} | {{ file.Commits.Count }} |
    {%- endfor -%}
{%- endif %}

## {{ tr("report.markdown.activity.title") }}

| {{ tr("report.markdown.col.languages") }} | {{ tr("report.markdown.col.commits") }} | {{ tr("report.markdown.col.bus_factor") }} | {{ tr("report.markdown.col.top_contributors") }} |
| --- | --- | --- | --- |
{% for languageName,language in projectAggregated.ByProgrammingLanguage -%}
| **{{ languageName }}** | {{ language.CommitCountForPeriod }} | {{ language.BusFactor }} | {% for contributor in language.TopCommitters -%}
{{ contributor.Name }} ({{ contributor.Count }}) {% if not loop.last %}, {% endif %} |
{%- endfor %}
{%- endfor %}

> 
> 💡 {{ tr("report.markdown.help.title") }}
>
> - {{ tr("report.markdown.help.bus_factor") }}
> - {{ tr("report.markdown.help.top_contributors") }}
> - {{ tr("report.markdown.help.commits") }}


## {{ tr("report.markdown.improve.title") }}

{{ tr("report.markdown.improve.text") }}

{{ tr("report.markdown.improve.contribute") }}

{{ tr("report.markdown.improve.thanks") }}
