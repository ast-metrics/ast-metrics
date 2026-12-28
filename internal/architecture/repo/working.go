package repo

import "os"

// ReadWorkingFiles reports per-file errors to the visitor, so an unreadable
// file need not invalidate unrelated packages. A returned error means the
// repository itself could not be opened. Keep reads inside the root even
// if a path has become a symlink since the graph was built.
func (r *Repo) ReadWorkingFiles(paths []string, visit func(string, []byte, error)) error {
	if len(paths) == 0 {
		return nil
	}
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, file := range paths {
		src, err := root.ReadFile(file)
		visit(file, src, err)
	}
	return nil
}
