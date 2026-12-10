"""Check the TypeScript imports archdump reads against the compiler's own."""
import json, os, subprocess, sys
repo, tsconfig, roots = sys.argv[1], sys.argv[2], sys.argv[3:]
truth = json.loads(subprocess.run(['node', os.path.join(os.path.dirname(__file__), 'ts_truth.js'), repo, tsconfig, *roots], capture_output=True, text=True, check=True).stdout)
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
files = set(truth['files']) & set(dump['files'])
keep = lambda es: {(a, b) for a, b in es if a in files and b in files and a != b}
module, declaring = keep(truth['module']), keep(truth['declaring'])
ours = keep((a, b) for a, t in dump['imports'].items() for b in t)
allowed = module | declaring
print(f"{os.path.basename(repo)}: files {len(files)}, imports the compiler resolves {len(module)}, declaring files behind them {len(declaring - module)}")
print(f"  found {len(ours & module)}/{len(module)} of the imports ({len(ours & module)/max(1,len(module)):.3f}), {len(ours & (declaring - module))}/{len(declaring - module)} of the declaring files")
print(f"  ours {len(ours)}, of which wrong {len(ours - allowed)} (precision {len(ours & allowed)/max(1,len(ours)):.3f})")
n = int(os.environ.get('N', 8))
for a, b in sorted(module - ours)[:n]: print('   missed', a, '->', b)
for a, b in sorted(ours - allowed)[:n]: print('   wrong ', a, '->', b)
# What the compiler could not name is not wrong for that: an edge that follows
# the imports of the file through what they forward is a declaring file too.
import collections
fwd = collections.defaultdict(set)
for a, b in module: fwd[a].add(b)
def reached(a, b):
    todo, seen = [(x, 1) for x in fwd[a]], set()
    while todo:
        x, d = todo.pop()
        if x == b: return True
        if x in seen or d >= 6: continue
        seen.add(x); todo.extend((y, d + 1) for y in fwd[x])
    return False
left = sorted(e for e in ours - allowed if not reached(*e))
print(f"  of the {len(ours - allowed)} the compiler does not name, {len(ours - allowed) - len(left)} sit behind what the file imports, {len(left)} do not")
for a, b in left[:n]: print('   unreached', a, '->', b)
