"""Compute the propagation cost of a project again, from the imports alone,
without any of the code that computes it for the page.

    ARCHDUMP=... python3 propagation.py <repo>

MacCormack, Rusnak and Baldwin: the density of the visibility matrix, the
transitive closure of the dependencies between files, diagonal included.
"""
import json, os, subprocess, sys
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], sys.argv[1]], capture_output=True, text=True, check=True).stdout)
files = dump['model']; index = {f: i for i, f in enumerate(files)}
out = [[index[t] for t in dump['imports'].get(f, []) if t in index] for f in files]
total = 0
for start in range(len(files)):
    seen = {start}; stack = [start]
    while stack:
        for t in out[stack.pop()]:
            if t not in seen: seen.add(t); stack.append(t)
    total += len(seen)
print(f"{len(files)} files, propagation cost {100 * total / len(files) ** 2:.2f}%")
