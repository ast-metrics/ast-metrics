package report

import "testing"

func TestReportURLPreservesReservedCharacters(t *testing.T) {
	if got := localReportURL("/a b/#1?x/index.html"); got != "file:///a%20b/%231%3Fx/index.html" {
		t.Fatal(got)
	}
}
