"""Compare the imports read between the files of a Rust crate with the module
dependencies cargo-modules reads with rust-analyzer.

    ARCHDUMP=... CARGO_MODULES=... python3 rs_graph.py <repo> <crate dir> <package> [--bin name]
"""
import json, os, re, subprocess, sys
repo, crate, package = sys.argv[1], sys.argv[2].strip('/'), sys.argv[3]
target = ['--bin', sys.argv[5]] if len(sys.argv) > 5 else ['--lib']
dot = subprocess.run([os.environ['CARGO_MODULES'], 'dependencies', *target, '-p', package, '--no-externs', '--no-sysroot', '--cfg-test'], cwd=repo, capture_output=True, text=True).stdout
kinds, edges, owns = {}, [], []
for line in dot.splitlines():
    m = re.match(r'\s*"([^"]+)" \[label="([^|"]*)\|', line)
    if m: kinds[m.group(1)] = m.group(2)
    m = re.match(r'\s*"([^"]+)" -> "([^"]+)" \[label="(\w+)"', line)
    if m and m.group(3) == 'uses': edges.append((m.group(1), m.group(2)))
    if m and m.group(3) == 'owns': owns.append((m.group(1), m.group(2)))
modules = {p for p, k in kinds.items() if k.endswith('mod') or k == 'crate'}
root = next(p for p, k in kinds.items() if k == 'crate')
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
src = crate + '/src/' if crate else 'src/'
files = [f for f in dump['files'] if f.startswith(src)]
entry = src + ('main.rs' if target[0] == '--bin' else 'lib.rs')
of_file = {}
for f in files:
    rel = f[len(src):-3]
    if f == entry: of_file[root] = f
    elif rel in ('lib', 'main'): continue
    else: of_file[root + '::' + '::'.join(p for p in rel.split('/') if p != 'mod')] = f
def module(path):
    while path not in modules and '::' in path: path = path.rsplit('::', 1)[0]
    return path
def file(path):
    path = module(path)
    while path not in of_file and '::' in path: path = path.rsplit('::', 1)[0]
    return of_file.get(path)
ref = set()
for a, b in edges:
    fa, fb = file(a), file(b)
    if fa and fb and fa != fb: ref.add((fa, fb))
# A `mod x;` makes the file that declares it depend on the file of x:
# cargo-modules draws that as an ownership, not as a use.
declared = set()
for a, b in owns:
    if b in modules:
        fa, fb = file(a), file(b)
        if fa and fb and fa != fb: declared.add((fa, fb))
ours = {(a, b) for a, targets in dump['imports'].items() if a in of_file.values() for b in targets if b in of_file.values() and a != b}
ours -= declared - ref
both = ref & ours
print(f"{package}: declared with mod {len(declared)}; files {len(of_file)}; reference edges {len(ref)}, ours {len(ours)}, in both {len(both)}; recall {len(both)/max(1,len(ref)):.3f}, precision {len(both)/max(1,len(ours)):.3f}")
for a, b in sorted(ref - ours)[:int(os.environ.get('N', 6))]: print(f"   missed  {a[len(src):]} -> {b[len(src):]}")
for a, b in sorted(ours - ref)[:int(os.environ.get('N', 6))]: print(f"   extra   {a[len(src):]} -> {b[len(src):]}")
