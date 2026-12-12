package deps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A specifier that is neither relative nor a package of node_modules names a
// module of the project in one of two ways: by the name of a package of the
// workspace ("@nestjs/common/internal"), or by an alias of the compiler
// ("@/components/button", from the paths of a tsconfig.json). Both are read
// from the manifests the way the compiler reads them.

// manifest is what a package.json says of where a package starts.
type manifest struct {
	Name    string          `json:"name"`
	Main    string          `json:"main"`
	Module  string          `json:"module"`
	Types   string          `json:"types"`
	Source  string          `json:"source"`
	Exports json.RawMessage `json:"exports"`
}

// entries lists where the package may start, the declared places first.
func (m manifest) entries() []string {
	var entries []string
	var exports map[string]json.RawMessage
	if json.Unmarshal(m.Exports, &exports) == nil {
		entries = append(entries, targetsOf(exports["."])...)
	} else {
		entries = append(entries, targetsOf(m.Exports)...)
	}
	return append(entries, m.Source, m.Types, m.Module, m.Main, "index", "src/index", "lib/index")
}

// targetsOf reads the files an entry of exports names, conditions included.
func targetsOf(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var conditions map[string]json.RawMessage
	if json.Unmarshal(raw, &conditions) != nil {
		return nil
	}
	var targets []string
	for _, condition := range []string{"source", "types", "import", "default", "require"} {
		targets = append(targets, targetsOf(conditions[condition])...)
	}
	return targets
}

// built are the directories a package is compiled to: an entry found there
// stands for the source it was compiled from.
var built = []string{"dist", "build", "lib", "out", "esm", "cjs"}

// workspace knows the packages and the compiler aliases of the project.
type workspace struct {
	modules *moduleIndex
	// byAbsolute maps the absolute path of a file onto the path it is
	// known by.
	byAbsolute map[string]string
	// packages maps the name of a package onto its roots: the manifest at
	// the top of a repository often carries the name of one of its packages.
	packages map[string][]string
	entries  map[string][]string
	// configs remembers the aliases declared for a directory, nil when
	// there are none.
	configs map[string]*aliases
}

// aliases are the paths of a tsconfig.json, with the directory they start
// from.
type aliases struct {
	base  string
	paths map[string][]string
	// rooted tells that baseUrl was set: a bare specifier is then looked
	// for under it.
	rooted bool
}

func newWorkspace(modules *moduleIndex) *workspace {
	return &workspace{modules: modules, byAbsolute: map[string]string{}, packages: map[string][]string{}, entries: map[string][]string{}, configs: map[string]*aliases{}}
}

func (w *workspace) addFile(path string) {
	if absolute, err := filepath.Abs(path); err == nil {
		w.byAbsolute[absolute] = path
	}
}

// addRoot reads the manifest of a package root, once.
func (w *workspace) addRoot(root string) {
	if _, seen := w.entries[root]; seen {
		return
	}
	w.entries[root] = nil
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return
	}
	var m manifest
	if json.Unmarshal(data, &m) != nil || m.Name == "" {
		return
	}
	w.entries[root] = m.entries()
	w.packages[m.Name] = append(w.packages[m.Name], root)
	// The deepest root first: it is the package, the others hold it.
	sort.Slice(w.packages[m.Name], func(i, j int) bool {
		a, b := w.packages[m.Name][i], w.packages[m.Name][j]
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		return a < b
	})
}

// file returns the analyzed file an absolute path without extension names,
// index files included.
func (w *workspace) file(absolute string) string {
	absolute = filepath.Clean(absolute)
	if path, found := w.byAbsolute[absolute]; found {
		return path
	}
	stripped := stripResolveExtension(absolute)
	for _, extension := range []string{".ts", ".tsx", ".mts", ".cts"} {
		if path, found := w.byAbsolute[stripped+extension]; found {
			return path
		}
	}
	for _, extension := range []string{".ts", ".tsx", ".mts", ".cts"} {
		if path, found := w.byAbsolute[filepath.Join(stripped, "index"+extension)]; found {
			return path
		}
	}
	return ""
}

// source looks for the file a path of a package names, taking a compiled
// file for the source it comes from.
func (w *workspace) source(root, relative string) string {
	relative = filepath.FromSlash(strings.TrimPrefix(relative, "./"))
	if target := w.file(filepath.Join(root, relative)); target != "" {
		return target
	}
	first, rest, nested := strings.Cut(filepath.ToSlash(relative), "/")
	for _, directory := range built {
		if first != directory || !nested {
			continue
		}
		for _, origin := range []string{"src", ""} {
			if target := w.file(filepath.Join(root, origin, filepath.FromSlash(rest))); target != "" {
				return target
			}
		}
	}
	return ""
}

// inPackage resolves a specifier naming a package of the workspace. known
// tells that it names one, whether or not a file was found.
func (w *workspace) inPackage(specifier string) (target string, known bool) {
	name, rest := specifier, ""
	for {
		if roots, found := w.packages[name]; found {
			for _, root := range roots {
				if rest == "" {
					for _, entry := range w.entries[root] {
						if entry == "" {
							continue
						}
						if target := w.source(root, entry); target != "" {
							return target, true
						}
					}
					continue
				}
				for _, origin := range []string{"", "src"} {
					if target := w.source(root, filepath.Join(origin, filepath.FromSlash(rest))); target != "" {
						return target, true
					}
				}
			}
			return "", true
		}
		cut := strings.LastIndexByte(name, '/')
		if cut < 0 {
			return "", false
		}
		if rest == "" {
			rest = name[cut+1:]
		} else {
			rest = name[cut+1:] + "/" + rest
		}
		name = name[:cut]
	}
}

// aliased resolves a specifier through the aliases in force where the
// importing file sits.
func (w *workspace) aliased(from, specifier string) (target string, known bool) {
	absolute, err := filepath.Abs(from)
	if err != nil {
		return "", false
	}
	for config := w.configFor(filepath.Dir(absolute)); config != nil; config = nil {
		best, bestPrefix, bestSuffix := "", "", ""
		for pattern := range config.paths {
			prefix, suffix, wild := strings.Cut(pattern, "*")
			if !wild {
				if pattern == specifier {
					best, bestPrefix, bestSuffix = pattern, pattern, ""
					break
				}
				continue
			}
			if len(specifier) >= len(prefix)+len(suffix) && strings.HasPrefix(specifier, prefix) && strings.HasSuffix(specifier, suffix) && len(prefix) >= len(bestPrefix) && best != specifier {
				best, bestPrefix, bestSuffix = pattern, prefix, suffix
			}
		}
		if best != "" {
			matched := ""
			if strings.Contains(best, "*") {
				matched = specifier[len(bestPrefix) : len(specifier)-len(bestSuffix)]
			}
			for _, substitute := range config.paths[best] {
				candidate := filepath.Join(config.base, filepath.FromSlash(strings.Replace(substitute, "*", matched, 1)))
				if target := w.file(candidate); target != "" {
					return target, true
				}
			}
			return "", true
		}
		if config.rooted {
			if target := w.file(filepath.Join(config.base, filepath.FromSlash(specifier))); target != "" {
				return target, true
			}
		}
	}
	return "", false
}

// configFor returns the aliases of the nearest tsconfig.json or
// jsconfig.json from a directory up.
func (w *workspace) configFor(directory string) *aliases {
	if config, seen := w.configs[directory]; seen {
		return config
	}
	var config *aliases
	for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
		if found := readAliases(filepath.Join(directory, name), 0); found != nil {
			config = found
			break
		}
	}
	if config == nil {
		if parent := filepath.Dir(directory); parent != directory {
			config = w.configFor(parent)
		}
	}
	w.configs[directory] = config
	return config
}

// readAliases reads the paths and the baseUrl of a tsconfig, following what
// it extends when it declares none itself. A file that exists and declares
// nothing still stops the search: it is the configuration in force there.
func readAliases(file string, depth int) *aliases {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var config struct {
		Extends         json.RawMessage `json:"extends"`
		CompilerOptions struct {
			BaseURL *string             `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if json.Unmarshal(plainJSON(data), &config) != nil {
		return &aliases{}
	}
	directory := filepath.Dir(file)
	found := &aliases{base: directory, paths: config.CompilerOptions.Paths}
	if config.CompilerOptions.BaseURL != nil {
		found.base, found.rooted = filepath.Join(directory, filepath.FromSlash(*config.CompilerOptions.BaseURL)), true
	}
	if len(found.paths) > 0 || found.rooted || depth >= 5 {
		return found
	}
	var parents []string
	var one string
	if json.Unmarshal(config.Extends, &one) == nil {
		parents = []string{one}
	} else {
		json.Unmarshal(config.Extends, &parents)
	}
	for _, parent := range parents {
		if !strings.HasPrefix(parent, ".") {
			continue
		}
		target := filepath.Join(directory, filepath.FromSlash(parent))
		if !strings.HasSuffix(target, ".json") {
			target += ".json"
		}
		if inherited := readAliases(target, depth+1); inherited != nil && (len(inherited.paths) > 0 || inherited.rooted) {
			return inherited
		}
	}
	return found
}

// plainJSON strips what a tsconfig allows and JSON does not: comments and
// trailing commas.
func plainJSON(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case inString:
			out = append(out, c)
			if c == '\\' && i+1 < len(data) {
				i++
				out = append(out, data[i])
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
			out = append(out, c)
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
			out = append(out, '\n')
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
		case c == ',':
			j := i + 1
			for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\n' || data[j] == '\r') {
				j++
			}
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				continue
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}
