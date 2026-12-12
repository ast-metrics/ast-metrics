package module

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// builtins are the modules that ship with Node.js.
var builtins = func() map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Fields(`assert async_hooks buffer child_process cluster console constants crypto
		dgram diagnostics_channel dns domain events fs http http2 https inspector module net os path perf_hooks
		process punycode querystring readline repl sqlite stream string_decoder sys test timers tls trace_events
		tty url util v8 vm wasi worker_threads zlib`) {
		set[name] = true
	}
	return set
}()

var (
	shadows  sync.Map
	declared sync.Map
)

// dependenciesOf reads the packages a manifest declares it depends on.
func dependenciesOf(root string) map[string]bool {
	if known, found := declared.Load(root); found {
		return known.(map[string]bool)
	}
	names := map[string]bool{}
	var manifest struct {
		Dependencies         map[string]any `json:"dependencies"`
		DevDependencies      map[string]any `json:"devDependencies"`
		PeerDependencies     map[string]any `json:"peerDependencies"`
		OptionalDependencies map[string]any `json:"optionalDependencies"`
	}
	if data, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil && json.Unmarshal(data, &manifest) == nil {
		for _, group := range []map[string]any{manifest.Dependencies, manifest.DevDependencies, manifest.PeerDependencies, manifest.OptionalDependencies} {
			for name := range group {
				names[name] = true
			}
		}
	}
	declared.Store(root, names)
	return names
}

// Outside spells a module that comes from outside the package the one way
// nothing of the package can be mistaken for: "repl" written in a package
// that has a repl directory at its root becomes "node:repl", and "multer"
// next to a multer directory "npm:multer". Anchoring spells "./repl" written
// at that root the same four letters, and the two must not be read as one.
// It only happens for a module of Node.js or a dependency the manifest
// declares, when something at the root carries its name; every other
// specifier is returned as written.
func Outside(from Location, specifier string) string {
	if isRelative(specifier) || strings.Contains(specifier, ":") || strings.HasPrefix(specifier, "@") {
		return specifier
	}
	first, _, _ := strings.Cut(specifier, "/")
	scheme := ""
	switch {
	case builtins[first]:
		scheme = "node:"
	case dependenciesOf(from.Root)[first]:
		scheme = "npm:"
	default:
		return specifier
	}
	key := from.Root + "\x00" + first
	shadowed, known := shadows.Load(key)
	if !known {
		shadowed = false
		for _, name := range []string{first, first + ".ts", first + ".tsx"} {
			if _, err := os.Stat(filepath.Join(from.Root, name)); err == nil {
				shadowed = true
				break
			}
		}
		shadows.Store(key, shadowed)
	}
	if shadowed.(bool) {
		return scheme + specifier
	}
	return specifier
}
