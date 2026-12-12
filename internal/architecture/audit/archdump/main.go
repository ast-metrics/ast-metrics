// Command archdump writes what the architecture reads of a project as JSON:
// the files, the imports resolved between them, and the layers of the map.
// It is what the readings are checked against reference tools with.
//
//	go run ./internal/architecture/audit/archdump [-cover a,b,c | -groups file.json] <path>
//
// -cover levels the given directories instead of the components of the map,
// to compare with layers a project declares.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

type node struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Group int    `json:"group"`
	Files int    `json:"files"`
}

type edge struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Imports int    `json:"imports"`
	Back    bool   `json:"back"`
}

type dump struct {
	Root  string   `json:"root"`
	Files []string `json:"files"`
	Tests []string `json:"tests"`
	// Model lists the files the architecture is read from: those of Files
	// that are neither tests, nor generated, nor data.
	Model     []string            `json:"model"`
	Imports   map[string][]string `json:"imports"`
	Libraries map[string][]string `json:"libraries"`
	Nodes     []node              `json:"nodes"`
	Edges     []edge              `json:"edges"`
	// Copies names, per file, the lines that exist elsewhere, with -copies.
	Copies map[string][]int `json:"copies,omitempty"`
	// Rework counts, per file, the lines written and rewritten early, with
	// -rework.
	Rework map[string]arch.Count `json:"rework,omitempty"`
}

func main() {
	cover := flag.String("cover", "", "directories to level, comma separated, instead of the map")
	groups := flag.String("groups", "", "a JSON file naming the component of each file, to level those instead")
	copies := flag.Bool("copies", false, "also name the lines that exist in more than one place")
	reworkAt := flag.Int64("rework", 0, "also count the lines rewritten within two weeks, as of this Unix time")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: archdump [-cover a,b,c] <path>")
		os.Exit(2)
	}
	r, err := repo.Open(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	graph, err := r.Tree()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := dump{Root: r.Root, Imports: graph.Imports, Libraries: graph.Libraries}
	for _, f := range graph.Files {
		if f.Test {
			out.Tests = append(out.Tests, f.Path)
		}
		out.Files = append(out.Files, f.Path)
	}
	m := arch.Build(graph, arch.Options{})
	for _, f := range m.Files {
		out.Model = append(out.Model, f.Path)
	}
	view := m.Map("", 20)
	if *cover != "" {
		ids := strings.Split(*cover, ",")
		sort.Strings(ids)
		view = m.Cover("", ids)
	}
	if *groups != "" {
		data, err := os.ReadFile(*groups)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		of := map[string]string{}
		if err := json.Unmarshal(data, &of); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		seen := map[string]bool{}
		var names []string
		for _, name := range of {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		sort.Strings(names)
		view = m.Group(names, func(path string) string { return of[path] })
	}
	layers := view.Layers()
	for i, n := range view.Nodes {
		out.Nodes = append(out.Nodes, node{ID: n.ID, Level: layers.Level[i], Group: layers.Group[i], Files: n.Files})
	}
	for i, e := range view.Edges {
		out.Edges = append(out.Edges, edge{From: view.Nodes[e.From].ID, To: view.Nodes[e.To].ID, Imports: e.Imports, Back: layers.Back[i]})
	}
	if *copies {
		m.ReadCopies(func(path string) []byte {
			content, _ := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(path)))
			return content
		})
		out.Copies = m.CopiedLines()
	}
	if *reworkAt > 0 {
		if found := architecture.Rework(r, m, time.Unix(*reworkAt, 0)); found != nil {
			out.Rework = found.Files
		}
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
