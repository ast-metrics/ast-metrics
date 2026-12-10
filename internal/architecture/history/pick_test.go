package history

import (
	"testing"
	"time"
)

func TestPickReadsTheLastCommitOfEveryMonth(t *testing.T) {
	at := func(date string) int64 {
		d, err := time.Parse("2006-01-02", date)
		if err != nil {
			t.Fatal(err)
		}
		return d.Unix()
	}
	var list []Commit
	for _, date := range []string{
		"2026-01-03", "2026-01-20", "2026-02-02", "2026-02-27", "2026-03-15",
		"2026-05-01", "2026-05-30", "2026-06-10", "2026-06-11", "2026-06-12",
		"2026-07-04", "2026-07-05", "2026-07-06",
	} {
		list = append(list, Commit{Sha: date, Time: at(date)})
	}
	var got []string
	for _, i := range pick(list, 12) {
		got = append(got, list[i].Sha)
	}
	want := []string{"2026-01-20", "2026-02-27", "2026-03-15", "2026-05-30", "2026-06-12", "2026-07-06"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
