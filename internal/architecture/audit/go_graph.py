"""Compare the Go imports archdump reads with go list's, package to package."""
import json, os, subprocess, sys
repo = sys.argv[1]
out = subprocess.run(['go', 'list', '-e', '-json=Dir,ImportPath,Imports,Module,GoFiles,CgoFiles,IgnoredGoFiles', './...'], cwd=repo, capture_output=True, text=True, env={**os.environ, 'GOFLAGS': '-mod=mod'}).stdout
dec, pos, pkgs = json.JSONDecoder(), 0, []
while pos < len(out):
    while pos < len(out) and out[pos].isspace(): pos += 1
    if pos >= len(out): break
    obj, pos = dec.raw_decode(out, pos); pkgs.append(obj)
by_path = {p['ImportPath']: os.path.relpath(p['Dir'], repo) for p in pkgs}
ref = set()
for p in pkgs:
    a = by_path[p['ImportPath']]
    for imp in p.get('Imports', []):
        if imp in by_path and by_path[imp] != a: ref.add((a, by_path[imp]))
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
tests = set(dump['tests'] or [])
d = lambda f: os.path.dirname(f) or '.'
ours = {(d(a), d(b)) for a, ts in dump['imports'].items() if a.endswith('.go') and a not in tests and not a.endswith('_test.go') for b in ts if b.endswith('.go') and d(a) != d(b)}
dirs = set(by_path.values())
ours_in = {e for e in ours if e[0] in dirs and e[1] in dirs}
both = ours_in & ref
print(f"{os.path.basename(repo)}: packages {len(dirs)}, reference edges {len(ref)}, ours {len(ours)} ({len(ours_in)} between listed packages), recall {len(both)/max(1,len(ref)):.3f}, precision {len(both)/max(1,len(ours)):.3f}")
for name, rows in (('missed', sorted(ref - ours)), ('extra', sorted(ours - ref))):
    print(' ', name, len(rows))
    for a, b in rows[:10]: print('   ', a, '->', b)
