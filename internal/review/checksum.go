package review

import (
	"os"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// FillChecksums computes a content checksum for every parsed file that does
// not have one yet. Engines do not fill this field; the review relies on it
// to skip files whose content is identical in both versions.
func FillChecksums(files []*pb.File) {
	for _, file := range files {
		if file == nil || file.Checksum != "" || file.Path == "" {
			continue
		}
		data, err := os.ReadFile(file.Path)
		if err != nil {
			continue
		}
		file.Checksum = engine.ContentChecksum(data)
	}
}
