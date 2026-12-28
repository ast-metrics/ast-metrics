package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
)

// ContentChecksum names what a file says, whatever its line endings. Git
// may check a file out with CRLF on Windows while the working copy keeps LF:
// the two are the same file, and must not read as a change.
func ContentChecksum(src []byte) string {
	sum := sha256.Sum256(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n")))
	return hex.EncodeToString(sum[:])
}
