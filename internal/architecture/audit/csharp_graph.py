"""Check the dependencies read between C# files against the names the files
write, with nothing but their text.

    ARCHDUMP=... python3 csharp_graph.py <repo>

A file depends on the file that declares a type when it writes the name of
the type, outside comments and strings, and the namespace of the type is in
sight: its own, one that encloses it, or one it uses. Only the type a file
is named after is looked for (Invoice in Invoice.cs), declared once in its
namespace: that is what can be told without a compiler.
"""
import json, os, re, subprocess, sys
repo = sys.argv[1]
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
files = [f for f in dump['files'] if f.endswith('.cs')]
strip = re.compile(r'/\*.*?\*/|//[^\n]*|@"(?:[^"]|"")*"|"(?:\\.|[^"\\\n])*"', re.S)
text, namespace, sight, declared = {}, {}, {}, {}
for f in files:
    t = strip.sub(' ', open(os.path.join(repo, f), errors='replace').read())
    text[f] = t
    spaces = re.findall(r'^\s*namespace\s+([\w.]+)', t, re.M)
    namespace[f] = spaces[0] if len(spaces) == 1 else None
    seen = set()
    for ns in spaces:
        parts = ns.split('.')
        for i in range(len(parts), 0, -1): seen.add('.'.join(parts[:i]))
    seen.update(re.findall(r'^\s*(?:global\s+)?using\s+([\w.]+)\s*;', t, re.M))
    sight[f] = seen
    base = os.path.basename(f)[:-3]
    if namespace[f] and re.search(r'\b(?:class|interface|struct|enum|record)\s+' + re.escape(base) + r'\b', t):
        declared.setdefault((namespace[f], base), []).append(f)
by_name = {}
for (ns, base), fs in declared.items():
    if len(fs) == 1: by_name.setdefault(base, []).append((ns, fs[0]))
words = {f: set(re.findall(r'\b[A-Z]\w*', text[f])) for f in files}
expected = set()
for f in files:
    for w in words[f]:
        hits = [g for ns, g in by_name.get(w, []) + by_name.get(w + 'Attribute', []) if ns in sight[f] and g != f]
        if len(hits) == 1: expected.add((f, hits[0]))
ours = {(a, b) for a in files for b in dump['imports'].get(a, []) if b.endswith('.cs') and a != b}
both = expected & ours
print(f"{len(files)} files; names written {len(expected)}, read here {len(both)} ({len(both)/max(1,len(expected)):.1%}); read here {len(ours)}, of which named {len(both)} ({len(both)/max(1,len(ours)):.1%})")
# What is read besides: does the file at least write the name of a type the
# other declares? When it does not, the dependency comes from a using alone.
types_of = {f: set(re.findall(r'\b(?:class|interface|struct|enum|record|delegate\s+\w+)\s+(\w+)', text[f])) for f in files}
besides = ours - expected
writes = {(a, b) for a, b in besides if any(t in words[a] or (t.endswith('Attribute') and t[:-9] in words[a]) for t in types_of[b])}
print(f"besides: {len(besides)}, of which {len(writes)} write the name of a type of the other file and {len(besides - writes)} come from a using alone")
# And among those: does the file write the name of any type of the namespace
# of the other file? Then the using is needed for that type, and the edges to
# the rest of the namespace are too many.
in_space = {}
for f in files:
    if namespace[f]: in_space.setdefault(namespace[f], set()).update(types_of[f])
alone = besides - writes
needless = {(a, b) for a, b in alone if namespace[b] and in_space[namespace[b]] & words[a]}
print(f"using alone: {len(alone)}, of which {len(needless)} from a namespace the file names another type of")
if os.environ.get('WHY'):
    import collections
    kinds = collections.Counter()
    for a, b in needless:
        for t in in_space[namespace[b]] & words[a]:
            for g in files:
                pass
            break
    for a, b in sorted(needless)[:8]: print("   needless", a, "->", b, sorted(in_space[namespace[b]] & words[a])[:3])
for a, b in sorted(expected - ours)[:int(os.environ.get('N', 6))]: print(f"   unread  {a} -> {b}")
for a, b in sorted(besides - writes)[:int(os.environ.get('N', 6))]: print(f"   using   {a} -> {b}")
