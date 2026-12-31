---
description: "Prepare a framework or library upgrade by tracing imports to callers and choosing tests for the affected behavior."
---

# Prepare a framework upgrade

Suppose you're upgrading Django and a settings API has changed. Which parts
of your application need a closer look? Start with the name used in imports.

```bash
ast-metrics who-uses django .
```

## Separate wrappers from callers

Pick one direct import and check whether it uses the changed API. If it
lives in a wrapper, follow its indirect users. For example, a billing
module may rely on a currency setting through a local configuration file.

```text
billing/invoice.py → config/currency.py → django.conf
```

Check the default currency and the behavior when the setting is absent.
Replace the example path below with the wrapper you found.

```bash
ast-metrics impact --explain config/currency.py
```

## Check the upgrade

Run the suggested tests before and after the upgrade. Check the framework's
migration notes for configuration changes, plugins and runtime hooks that
imports may miss. Then run `ast-metrics review --base main` to see whether
the adaptation introduced a new cycle or complex function.

For more detail, see [how library dependencies are traced](../advanced-usage/who-uses-a-library.md).
