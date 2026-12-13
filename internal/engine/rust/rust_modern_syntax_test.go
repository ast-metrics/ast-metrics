package rust

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax Rust gained since 1.65, with the version that added it.
func TestModernRustSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &RustRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "let else (1.65)",
			Code: `struct Config {
    path: String,
}

impl Config {
    fn load(raw: Option<String>) -> Self {
        let Some(path) = raw else {
            return Config { path: String::new() };
        };
        Config { path }
    }
}`,
			Classes:   []string{"Config"},
			Functions: []string{"load"},
		},
		{
			Name: "generic associated type (1.65)",
			Code: `trait Source {
    type Chunk<'a>
    where
        Self: 'a;

    fn chunk<'a>(&'a self) -> Self::Chunk<'a>;
}`,
			Classes:   []string{"Source"},
			Functions: []string{"chunk"},
		},
		{
			Name: "async fn and impl Trait in a trait (1.75)",
			Code: `trait Store {
    async fn save(&self, key: &str) -> bool;

    fn keys(&self) -> impl Iterator<Item = String>;
}`,
			Classes:   []string{"Store"},
			Functions: []string{"save", "keys"},
		},
		{
			Name: "C string literal (1.77)",
			Code: `fn name() -> &'static std::ffi::CStr {
    c"ast-metrics"
}`,
			Functions: []string{"name"},
		},
		{
			Name: "inline const expression (1.79)",
			Code: `fn buffer() -> [u8; 4] {
    const { [0u8; 4] }
}`,
			Functions: []string{"buffer"},
		},
		{
			Name: "expect attribute (1.81)",
			Code: `#[expect(dead_code, reason = "read by the report only")]
fn unused() -> u8 {
    0
}`,
			Functions: []string{"unused"},
		},
		{
			Name: "precise capturing (1.82)",
			Code: `fn labels<'a>(rows: &'a [String]) -> impl Iterator<Item = &'a str> + use<'a> {
    rows.iter().map(|row| row.as_str())
}`,
			Functions: []string{"labels"},
		},
		{
			Name: "async closure (1.85)",
			Code: `async fn run<F>(task: F) -> u8
where
    F: AsyncFn() -> u8,
{
    task().await
}

async fn twice() -> u8 {
    let task = async || 1u8;
    run(task).await + run(async || 2u8).await
}`,
			Functions: []string{"run", "twice"},
		},
		{
			Name: "let chain (1.88)",
			Code: `fn total(left: Option<u8>, right: Option<u8>) -> u8 {
    if let Some(a) = left
        && let Some(b) = right
        && a > b
    {
        return a - b;
    }
    0
}`,
			Functions: []string{"total"},
		},
	})
}
