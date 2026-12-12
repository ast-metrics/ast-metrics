package architecture

import (
	"reflect"
	"strings"
	"testing"
)

const pasted = `# Notes

## Architecture

These rules describe the code as it is: they were read from its imports by ` + "`ast-metrics`" + `, not written by hand.

- **Entry points** (nothing imports them): ` + "`cmd`" + `
- **Features** (they use more than they are used): ` + "`billing`, `old`" + `
- **Foundations** (they import no other component): ` + "`money`" + `

1 import path breaks this rule today.

- ` + "`money` imports `billing`" + ` (2 imports)

Before you call a change done, run the check.

- **Shared** helpers of mine live in ` + "`util`" + `
- ` + "`cmd` imports `util`" + ` (allowed)

## Something else

- **Features** of the product: ` + "`unrelated`" + `
`

func TestRulesPastedOnceAreComparedWithTheCode(t *testing.T) {
	now := readRules(strings.Split("## Architecture\n\nThese rules describe the code as it is.\n\n"+
		"- **Entry points** (nothing imports them): `cmd`\n"+
		"- **Features** (they use more than they are used): `shipping`\n"+
		"- **Shared** (they are used more than they use): `billing`\n"+
		"- **Foundations** (they import no other component): `money`\n\n"+
		"- `billing` imports `shipping` (1 import)\n", "\n"))
	lines := strings.Split(pasted, "\n")
	got := now.since(readRules(lines[4:]))
	want := []string{
		"`billing` now imports `shipping`, against the layers",
		"`billing` went from the features to the shared",
		"`money` no longer imports `billing` against the layers",
		"`old` is no longer a component",
		"`shipping` is not in them: it is among the features now",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	// The same rules, pasted today, have nothing to tell.
	if same := now.since(now); len(same) != 0 {
		t.Errorf("rules compared with themselves: %q", same)
	}
}
