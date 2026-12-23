package review

import (
	"os"
	"path/filepath"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
)

func TestFillChecksums(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	assert.NoError(t, os.WriteFile(path, []byte("package a"), 0644))

	same1 := &pb.File{Path: path}
	same2 := &pb.File{Path: path}
	missing := &pb.File{Path: filepath.Join(dir, "missing.go")}
	preset := &pb.File{Path: path, Checksum: "already"}

	FillChecksums([]*pb.File{same1, same2, missing, preset, nil})

	assert.NotEmpty(t, same1.Checksum)
	assert.Equal(t, same1.Checksum, same2.Checksum)
	assert.Empty(t, missing.Checksum)
	assert.Equal(t, "already", preset.Checksum)
}

// On Windows, git checks the base out with CRLF while the working copy may
// keep LF: the file did not change.
func TestAFileReadsTheSameWhateverItsLineEndings(t *testing.T) {
	dir := t.TempDir()
	lf, crlf := filepath.Join(dir, "lf.go"), filepath.Join(dir, "crlf.go")
	if err := os.WriteFile(lf, []byte("package a\nfunc A() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(crlf, []byte("package a\r\nfunc A() {}\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := []*pb.File{{Path: lf}, {Path: crlf}}
	FillChecksums(files)
	if files[0].Checksum == "" || files[0].Checksum != files[1].Checksum {
		t.Fatalf("%q != %q", files[0].Checksum, files[1].Checksum)
	}
}
