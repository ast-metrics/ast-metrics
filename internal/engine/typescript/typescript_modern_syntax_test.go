package typescript

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax TypeScript gained since 4.3, with the version that added
// it, and the ECMAScript syntax that came with them.
func TestModernTypeScriptSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &TypeScriptRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "override on a method (4.3)",
			Code: `class Base {
    read(): string {
        return ""
    }
}

export class Lines extends Base {
    override read(): string {
        return "line"
    }
}`,
			Classes:   []string{"Base", "Lines"},
			Functions: []string{"read", "read"},
		},
		{
			Name: "variance annotation on a type parameter (4.7)",
			Code: `export interface Producer<out T> {
    read(): T
}`,
			Gap: "tree-sitter-typescript 0.23.2 reads no in or out on a type parameter, of an interface, a class or a type alias",
		},
		{
			Name: "private field and static block (ES2022)",
			Code: `export class Counter {
    static #total = 0

    static {
        Counter.#total = 1
    }

    #count = 0

    increment(): number {
        this.#count += 1
        return this.#count
    }

    static holds(value: unknown): boolean {
        return #count in (value as object)
    }
}`,
			Classes:   []string{"Counter"},
			Functions: []string{"increment", "holds"},
		},
		{
			Name: "satisfies operator (4.9)",
			Code: `type Levels = Record<string, number>

export const levels = {
    error: 3,
    warning: 2,
} satisfies Levels

export function level(name: keyof typeof levels): number {
    return levels[name]
}`,
			Functions: []string{"level"},
		},
		{
			Name: "const type parameter (5.0)",
			Code: `export function names<const T extends readonly string[]>(values: T): T {
    return values
}`,
			Functions: []string{"names"},
		},
		{
			Name: "decorator and auto-accessor (5.0)",
			Code: `function logged(target: unknown, context: ClassMethodDecoratorContext) {
    return target
}

export class Report {
    accessor title: string = ""

    @logged
    render(): string {
        return this.title
    }
}`,
			Classes:   []string{"Report"},
			Functions: []string{"logged", "render"},
		},
		{
			Name: "using and await using declarations (5.2)",
			Code: `export async function read(open: () => Disposable, openAsync: () => AsyncDisposable): Promise<number> {
    using handle = open()
    await using stream = openAsync()
    return 1
}`,
			Functions: []string{"read"},
		},
		{
			Name: "import attributes (5.3)",
			Code: `import config from "./config.json" with { type: "json" }

export function name(): string {
    return config.name
}`,
			Functions: []string{"name"},
		},
	})
}
