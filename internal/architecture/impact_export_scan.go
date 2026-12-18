package architecture

import (
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// A failed read on either side invalidates the comparison for its entire
// scope. Otherwise a parse error could look like an API removal.
type exportScan struct {
	exportLanguage
	skipped map[string]bool
}

func (s exportScan) skip(files []string) {
	for _, file := range files {
		s.skipped[s.scope(file)] = true
	}
}

func (s exportScan) base(repository *repo.Repo, ref string, files []string) declarations {
	result := declarations{}
	err := repository.ReadBlobs(ref, files, func(file string, data []byte) {
		if !s.read(result, file, data) {
			s.skipped[s.scope(file)] = true
		}
	})
	// Git may have returned a partial batch before failing.
	if err != nil {
		s.skip(files)
	}
	return result
}

func (s exportScan) current(repository *repo.Repo, files []string) declarations {
	result := declarations{}
	err := repository.ReadWorkingFiles(files, func(file string, src []byte, err error) {
		if err != nil || !s.read(result, file, src) {
			s.skipped[s.scope(file)] = true
		}
	})
	if err != nil {
		s.skip(files)
	}
	return result
}
