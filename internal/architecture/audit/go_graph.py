"""Compare the dependencies read between Go files with those the type
checker of Go sees.

    ARCHDUMP=... python3 go_graph.py <module dir> <truth.json>

truth.json is written by the program below, built on go/packages: a file
depends on another when it uses a function, a type, a variable, a constant,
a method or a field the other declares. See gotruth/main.go.
"""
import json, os, subprocess, sys
repo = sys.argv[1]
truth = json.load(open(sys.argv[2]))
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
tests = set(dump['tests'])
files = {f for f in dump['files'] if f.endswith('.go') and f not in tests} & set(truth['files'])
ref = {(a, b) for a, targets in truth['edges'].items() for b in targets if a in files and b in files}
ours = {(a, b) for a in files for b in dump['imports'].get(a, []) if b in files and a != b}
both = ref & ours
inside = lambda edges: sum(1 for a, b in edges if os.path.dirname(a) == os.path.dirname(b))
print(f"{len(files)} files; type checker {len(ref)} ({inside(ref)} inside a package), here {len(ours)} ({inside(ours)} inside a package), both {len(both)}")
print(f"   of the type checker's, read here {len(both)/max(1,len(ref)):.1%}; of ours, confirmed {len(both)/max(1,len(ours)):.1%}")
written = lambda a, b: os.path.dirname(a) == os.path.dirname(b) or (os.path.dirname(b) or '.') in truth.get('imports', {}).get(a, [])
said = {e for e in ref if written(*e)}
print(f"   {len(ref) - len(said)} of the type checker's come through a type, from a package the file does not import; of the {len(said)} others, read here {len(said & ours)/max(1,len(said)):.1%}")
extra = ours - ref
print(f"   {len(extra)} read here besides, {sum(1 for e in extra if written(*e))} of them to a package the file imports or its own (a package imported for what it does when loaded is kept whole)")
for a, b in sorted(ref - ours)[:int(os.environ.get('N', 5))]: print(f"   missed  {a} -> {b}")
for a, b in sorted(ours - ref)[:int(os.environ.get('N', 5))]: print(f"   extra   {a} -> {b}")
