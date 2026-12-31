---
description: "Analyze a project in your language, explore a real release and see how AST Metrics finds related tests."
---

# Choose your language

Start with a report from the [project gallery](../gallery/index.md) or
[install AST Metrics](../getting-started/install.md) and run it from your
repository root. Each guide follows one dependency from a test to source code.

| Guide | Example project | Dependency to look for |
|---|---|---|
| [PHP](php.md) | Monolog | Imported class |
| [Python](python.md) | Django | Named import |
| [Go](go.md) | Gin | Same-package call |
| [TypeScript](typescript.md) | Zod | Relative import |
| [Java](java.md) | Mockito | Same-package type |
| [C#](csharp.md) | Dapper | Namespace import |
| [Ruby](ruby.md) | Jekyll | Relative require |
| [Rust](rust.md) | clap | Crate module |
| [C++](cpp.md) | {fmt} | Local header |

[Rattle](rattle.md) support is experimental. Its parser measures functions,
with limitations on dependencies across files.

If a file is missing, check the analyzed path, exclusions and extensions
with `ast-metrics doctor` and `ast-metrics analyze --help`.
