package scm

type Commit struct {
	Hash string
	// Author is the display name of the author, resolved through .mailmap (%aN)
	Author string
	// Email is the author address, resolved through .mailmap (%aE). It is only
	// used to resolve an avatar, and stays empty when git records none.
	Email     string
	Timestamp int
	Files     []string
}
