"""Check the imports read between Java files against the imports the files
write themselves, resolved here with nothing but the package and the name
of the class each file declares.

    ARCHDUMP=... python3 java_graph.py <repo>

A Java import names a class in full: `import a.b.C;` is the file that
declares C in package a.b, when the project holds one. That gives the
dependencies that are written, not those that are not (a class of the same
package is used without an import), so it measures what is missed, and
what is found besides is sorted: same package, or not.
"""
import json, os, re, subprocess, sys
repo = sys.argv[1]
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
files = [f for f in dump['files'] if f.endswith('.java')]
package, declared, imports = {}, {}, {}
strip = re.compile(r'/\*.*?\*/|//[^\n]*', re.S)
for f in files:
    text = strip.sub('', open(os.path.join(repo, f), errors='replace').read())
    m = re.search(r'^\s*package\s+([\w.]+)\s*;', text, re.M)
    package[f] = m.group(1) if m else ''
    # The class a file is named after is the one others import.
    declared.setdefault((package[f] + '.' if package[f] else '') + os.path.basename(f)[:-5], []).append(f)
    imports[f] = re.findall(r'^\s*import\s+(static\s+)?([\w.]+?)(\.\*)?\s*;', text, re.M)
ref = set()
for f in files:
    for static, name, star in imports[f]:
        if star and not static: continue  # a whole package: which class is not written
        # a.b.C, a.b.C.Inner, and for a static import a.b.C.member or a.b.C.*
        parts = name.split('.')
        for end in range(len(parts), 0, -1):
            hit = declared.get('.'.join(parts[:end]))
            if hit:
                if len(hit) == 1 and hit[0] != f: ref.add((f, hit[0]))
                break
ours = {(a, b) for a in files for b in dump['imports'].get(a, []) if b.endswith('.java') and a != b}
both = ref & ours
extra = ours - ref
same = {(a, b) for a, b in extra if package[a] == package[b]}
# A dependency read inside a package is true when the file writes the name
# of the class the other file declares, outside comments and strings.
texts = {}
def writes(a, b):
    if a not in texts:
        texts[a] = re.sub(r'"(\\.|[^"\\\n])*"', '""', strip.sub('', open(os.path.join(repo, a), errors='replace').read()))
    return re.search(r'\b' + re.escape(os.path.basename(b)[:-5]) + r'\b', texts[a]) is not None
written = {e for e in same if writes(*e)}
# And those it should have read: every class of the package whose name the
# file writes, when no import brings in another class of that name.
by_package = {}
for f in files: by_package.setdefault(package[f], []).append(f)
expected = set()
for f in files:
    named = {name.split('.')[-1] for static, name, star in imports[f] if not star and not static}
    for g in by_package[package[f]]:
        base = os.path.basename(g)[:-5]
        if g != f and base not in named and len(declared.get((package[g] + '.' if package[g] else '') + base, [])) == 1 and writes(f, g):
            expected.add((f, g))
print(f"within one package: {len(same)} read here, {len(written)} of them name the class; {len(expected)} names written, {len(expected & ours)} read here ({len(expected & ours)/max(1,len(expected)):.1%})")
for a, b in sorted(same - written)[:3]: print(f"   unnamed {a} -> {b}")
for a, b in sorted(expected - ours)[:int(os.environ.get('N', 6))]: print(f"   unread  {a} -> {b}")
print(f"{len(files)} files; written imports {len(ref)}, of which read here {len(both)} ({len(both)/max(1,len(ref)):.1%}); read here besides {len(extra)}, {len(same)} within one package")
for a, b in sorted(ref - ours)[:int(os.environ.get('N', 6))]: print(f"   missed  {a} -> {b}")
for a, b in sorted(extra - same)[:int(os.environ.get('N', 6))]: print(f"   other   {a} -> {b}")
