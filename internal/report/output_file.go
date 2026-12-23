package report

import (
	"os"
	"path/filepath"
)

// Each report owns its output directory. A checkout can have no build
// directory yet, and another report can be redirected somewhere else.
func prepareOutput(path string) error {
	return os.MkdirAll(filepath.Dir(path), 0755)
}

func createOutput(path string) (*os.File, error) {
	if err := prepareOutput(path); err != nil {
		return nil, err
	}
	return os.Create(path)
}

// WriteFile writes a complete report, creating missing parent directories.
func WriteFile(path string, data []byte, mode os.FileMode) error {
	if err := prepareOutput(path); err != nil {
		return err
	}
	return os.WriteFile(path, data, mode)
}
