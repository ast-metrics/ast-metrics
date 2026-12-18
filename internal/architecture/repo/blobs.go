package repo

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// ReadBlobs reads known files at a resolved commit in one Git process. A
// cached graph may have been built in a checkout that no longer exists.
func (r *Repo) ReadBlobs(sha string, paths []string, visit func(string, []byte)) error {
	if len(paths) == 0 {
		return nil
	}
	// Use the original line protocol on older Git installations unless a
	// path itself contains a line break.
	args := []string{"cat-file", "--batch"}
	delimiter := "\n"
	for _, name := range paths {
		if strings.ContainsAny(name, "\r\n") {
			delimiter = "\x00"
			args = append(args, "-z")
			break
		}
	}
	var input strings.Builder
	for _, name := range paths {
		input.WriteString(sha + ":" + name + delimiter)
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = r.Root
	cmd.Stdin = strings.NewReader(input.String())
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	err = readBatch(bufio.NewReader(pipe), paths, visit)
	if err != nil {
		pipe.Close()
		cmd.Wait()
		return err
	}
	return cmd.Wait()
}

func readBatch(reader *bufio.Reader, paths []string, visit func(string, []byte)) error {
	for _, name := range paths {
		header, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		var hash string
		var size int
		if _, err = fmt.Sscanf(header, "%s blob %d", &hash, &size); err != nil || size < 0 {
			return fmt.Errorf("cannot read Git blob for %q", name)
		}
		data := make([]byte, size)
		if _, err = io.ReadFull(reader, data); err != nil {
			return err
		}
		if end, err := reader.ReadByte(); err != nil || end != '\n' {
			return fmt.Errorf("incomplete Git blob for %q", name)
		}
		visit(name, data)
	}
	return nil
}
