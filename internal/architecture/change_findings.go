package architecture

// Findings is what the review found in a change, for the page to list next to
// the architecture. The review writes it: this package only shows it.
type Findings struct {
	// Headline and Stats sum up the review in a few words.
	Headline, Stats string
	// Total, High, Medium and Low count the problems.
	Total, High, Medium, Low int
	Files                    []FileFindings
	Improvements             []Finding
	// ParseErrors are the files left out of the review.
	ParseErrors []string
}

// FileFindings are the problems of a file, the worst first.
type FileFindings struct {
	File     string
	Findings []Finding
}

type Finding struct {
	Severity, File, Subject, Message, Advice string
	Line                                     int
}
