package conformance

// Regression tests for how an `else` holding an `if` is scored.
//
// Grammars that require braces around a plain else (TypeScript, Rust, PHP)
// always read `else` + `if` as an else-if continuation, on any row: a
// conventionally formatted `} else if (x) {` and the same code with `if` on
// the line after `else` must score the same. Ruby has no `else if`: it is a
// nested if on any row. `elsif` continues the chain.

import "testing"

func TestElseIfRowDoesNotChangeScore(t *testing.T) {
	// Each pair is the same else-if chain written two ways: `else if` on one
	// row, and `else` with the `if` on the next row. Both must score alike.
	pairs := []struct {
		name     string
		lang     string
		sameRow  string
		nextRow  string
		wantSame int32
	}{
		{
			name:     "typescript",
			lang:     langTS,
			sameRow:  "function f(a: number): number { if (a > 0) { return 1 } else if (a < 0) { return 2 } else { return 3 } }\n",
			nextRow:  "function f(a: number): number {\n\tif (a > 0) { return 1 }\n\telse\n\tif (a < 0) { return 2 }\n\telse { return 3 }\n}\n",
			wantSame: 3, // if + else if + else
		},
		{
			name:     "rust",
			lang:     langRust,
			sameRow:  "fn f(a: i32) -> i32 { if a > 0 { 1 } else if a < 0 { 2 } else { 3 } }\n",
			nextRow:  "fn f(a: i32) -> i32 {\n\tif a > 0 { 1 }\n\telse\n\tif a < 0 { 2 }\n\telse { 3 }\n}\n",
			wantSame: 3, // if + else if + else
		},
	}
	for _, p := range pairs {
		t.Run(p.name, func(t *testing.T) {
			if got := cognitiveOfF(t, p.lang, p.sameRow); got != p.wantSame {
				t.Errorf("same-row `else if`: cognitive = %d, want %d", got, p.wantSame)
			}
			if got := cognitiveOfF(t, p.lang, p.nextRow); got != p.wantSame {
				t.Errorf("`if` on the row after `else`: cognitive = %d, want %d (an else-if must not become a nested if)", got, p.wantSame)
			}
		})
	}
}

func TestBracelessRubyElseThenIfIsNested(t *testing.T) {
	// `else` then `if` on the next line is nested: if + else + nested if.
	const src = "def f(a)\n  if a > 0\n    1\n  else\n    if a < 0\n      2\n    end\n  end\nend\n"
	if got, want := cognitiveOfF(t, langRuby, src), int32(4); got != want {
		t.Errorf("ruby nested if in else: cognitive = %d, want %d", got, want)
	}

	// Ruby's real else-if is `elsif`, which stays a continuation: if + elsif + else.
	const elsif = "def f(a)\n  if a > 0\n    1\n  elsif a < 0\n    2\n  else\n    3\n  end\nend\n"
	if got, want := cognitiveOfF(t, langRuby, elsif), int32(3); got != want {
		t.Errorf("ruby elsif: cognitive = %d, want %d", got, want)
	}
}

func TestRubyElsifChainDoesNotDeepenLaterBranches(t *testing.T) {
	// Next elsif/else sits in elsif.alternative. if + elsif + else + nested if.
	// Nesting the alternative scores 6.
	const src = "def f(a)\n  if a > 2\n    1\n  elsif a > 1\n    2\n  else\n    if a > 0\n      3\n    end\n  end\nend\n"
	if got, want := cognitiveOfF(t, langRuby, src), int32(5); got != want {
		t.Errorf("ruby if/elsif/else with a nested if: cognitive = %d, want %d", got, want)
	}

	// A second elsif must not add a level: if + elsif + elsif + else + nested if.
	const deeper = "def f(a)\n  if a > 3\n    1\n  elsif a > 2\n    2\n  elsif a > 1\n    3\n  else\n    if a > 0\n      4\n    end\n  end\nend\n"
	if got, want := cognitiveOfF(t, langRuby, deeper), int32(6); got != want {
		t.Errorf("ruby if/elsif/elsif/else with a nested if: cognitive = %d, want %d", got, want)
	}
}

func TestRubySameLineElseIfIsNested(t *testing.T) {
	// Same-row `else if` still needs its own end: if + else + nested if.
	// As a continuation it scores 2.
	const src = "def f(a)\n  if a > 0; 1; else if a < 0; 2; end; end\nend\n"
	if got, want := cognitiveOfF(t, langRuby, src), int32(4); got != want {
		t.Errorf("ruby same-row else if: cognitive = %d, want %d", got, want)
	}
}
