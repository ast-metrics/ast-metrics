package report

import "testing"

func TestReportURLPreservesReservedCharacters(t *testing.T) {
	if got := localReportURL("/a b/#1?x/index.html"); got != "file:///a%20b/%231%3Fx/index.html" {
		t.Fatal(got)
	}
}

func TestOpenInstructionsNameTheReportDirectory(t *testing.T) {
	for path, want := range map[string]string{
		"./build/report/index.html": "💡 To open the report: ast-metrics open ./build/report",
		"my report/index.html":      `💡 To open the report: ast-metrics open "my report"`,
	} {
		if got := GetOpenInstructions(path); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
