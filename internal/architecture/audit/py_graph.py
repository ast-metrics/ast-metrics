"""Compare the import graph archdump reads with grimp's, file to file."""
import json, os, subprocess, sys
import grimp

repo, src, packages = sys.argv[1], sys.argv[2], sys.argv[3].split(',')
base = os.path.join(repo, src) if src != '.' else repo
sys.path.insert(0, base)
graph = grimp.build_graph(*packages, include_external_packages=False)

def path_of(module):
    p = os.path.join(base, *module.split('.'))
    for cand in (p + '.py', os.path.join(p, '__init__.py')):
        if os.path.exists(cand):
            return os.path.relpath(cand, repo)
    return None

ref = set()
for m in graph.modules:
    a = path_of(m)
    if not a: continue
    for t in graph.find_modules_directly_imported_by(m):
        b = path_of(t)
        if b and a != b: ref.add((a, b))

dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
known = {path_of(m) for m in graph.modules} - {None}
ours = {(a, b) for a, ts in dump['imports'].items() for b in ts if a in known and b in known and a != b}
files = set(dump['files'])
ref = {(a, b) for a, b in ref if a in files and b in files}
both = ours & ref
miss, extra = sorted(ref - ours), sorted(ours - ref)
print(f"{os.path.basename(repo)}: modules {len(known)} (ours sees {len(known & files)}), reference edges {len(ref)}, ours {len(ours)}, recall {len(both)/max(1,len(ref)):.3f}, precision {len(both)/max(1,len(ours)):.3f}")
if '-v' in sys.argv:
    for name, rows in (('missed', miss), ('extra', extra)):
        print(' ', name, len(rows))
        for a, b in rows[:int(os.environ.get('N', 12))]: print('   ', a, '->', b)
