---
description: "Explore a legacy codebase in ten minutes by tracing a feature through its imports and finding a test to read first."
---

# Explore an unfamiliar codebase in ten minutes

Imagine joining a team that maintains a web framework. Your first bug
involves JSON responses. Which files would you open?

## Minutes 1–3. Find the entry point

[Open Gin’s map](../gallery/gin/map.html) or create one for your checkout.

```bash
ast-metrics arch -o map.html
```

Open `map.html`. Pick a name you recognize from the issue. In Gin,
start with `render`. Use **From** to select it and inspect its outgoing
imports. Look for an import involved in formatting data.

## Minutes 4–6. Follow one dependency

In Gin, set **To** to `internal/json`. Inspect the example import and
follow the link back to the file. Another component, `binding`, also
depends on this helper.

```text
render  → internal/json
binding → internal/json
```

A change inside the shared helper could affect both. A change to the
response format might belong in `render` alone. Check the call sites
to decide which behavior the two components actually share.

## Minutes 7–10. Find a test to read

From a local checkout, substitute the path of the component you found.

```bash
ast-metrics impact --explain internal/json
```

Open a suggested test and read its assertions. If you're onboarding a
teammate, ask them to explain what would break if the helper changed.
Save [a diagram and a short note](share.md) about the answer in the project
documentation. If no test appears, [check for indirect links](related-tests.md).
