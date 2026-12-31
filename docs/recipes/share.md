---
description: "Export an architecture SVG for a README, share a pull request review or publish an HTML report on GitHub Pages."
---

# Share your analysis

Choose the smallest report that answers your reader's question.
Before sharing, check the exported files for private paths, code snippets,
author details and commit references.

## Add a diagram to a README

```bash
ast-metrics arch -o architecture.svg
```

Keep the SVG next to the README and include a sentence explaining what
to look for. For example, in a shop application you might write the following.

```markdown
Checkout sends orders to payments. Follow the arrows to see which modules
depend on the payment contract.

![Dependencies between checkout, orders and payments](architecture.svg)
```

Regenerate the diagram after moving modules. For an interactive map,
run `ast-metrics arch -o architecture.html`.

## Send a review to a teammate

```bash
ast-metrics review --base main -o review.md
ast-metrics review --base main -o review.html
```

Copy the relevant Markdown finding into the pull request and add a question
about the change. Send the standalone HTML file when your teammate needs
the [interactive detail](../review.html#change-0). For a summary focused
on imports, use `ast-metrics arch --since main -o changes.md`.

## Publish a project report on GitHub Pages

```bash
ast-metrics analyze --report-html=report .
```

1. Open `report/index.html` locally. Check the file explorer and team pages
   as well as the overview. Confirm that the intended audience can see the data.
2. For a public project, use a dedicated Pages publishing branch or repository.
   Place the **contents** of `report/` at the publishing root, keeping
   `index.html`, the data directory and all other assets together. Include
   an empty `.nojekyll` file for a branch-based static deployment.
3. In **Settings → Pages**, [select the publishing branch and root folder](https://docs.github.com/en/pages/getting-started-with-github-pages/configuring-a-publishing-source-for-your-github-pages-site).
   Check the published link in a fresh browser session and open a second page
   to verify that the assets load.

If the repository already serves a site, use a separate location to avoid
overwriting it. For a private review, share the directory as an archive
through an approved internal channel. The recipient should extract the
whole archive before opening `index.html`.

See the [project gallery](../gallery/index.md) for examples of reports
published side by side for two releases.
