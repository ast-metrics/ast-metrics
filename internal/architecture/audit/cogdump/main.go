// Command cogdump writes the cognitive complexity of every function of a
// tree as JSON, one entry per function: file, name, line, score. It is what
// the scores are checked against reference tools with.
//
//	go run ./internal/architecture/audit/cogdump <dir>
package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
	"github.com/ast-metrics/ast-metrics/internal/engine/python"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

type scored struct {
	File  string `json:"file"`
	Name  string `json:"name"`
	Line  int32  `json:"line"`
	Score int32  `json:"score"`
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: cogdump <dir>")
		os.Exit(2)
	}
	root := os.Args[1]
	parsers := map[string]func(string) (*pb.File, error){
		".go":  (&golang.GolangRunner{}).Parse,
		".ts":  (&typescript.TypeScriptRunner{}).Parse,
		".tsx": (&typescript.TypeScriptRunner{}).Parse,
		".py":  (&python.PythonRunner{}).Parse,
		".php": (&php.PhpRunner{}).Parse,
	}
	var out []scored
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == "vendor" || (strings.HasPrefix(name, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		parse, known := parsers[filepath.Ext(path)]
		if !known || strings.HasSuffix(path, ".d.ts") {
			return nil
		}
		file, err := parse(path)
		if err != nil || file == nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		for _, fn := range engine.GetFunctionsInFile(file) {
			if fn == nil || fn.CognitiveComplexity == nil {
				continue
			}
			out = append(out, scored{File: filepath.ToSlash(rel), Name: fn.GetName().GetShort(), Line: fn.GetLocation().GetStartLine(), Score: fn.GetCognitiveComplexity()})
		}
		return nil
	})
	json.NewEncoder(os.Stdout).Encode(out)
}
