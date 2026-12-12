"""Compare the includes read between C and C++ files with those clang
follows.

    ARCHDUMP=... python3 cpp_graph.py <repo> [include dirs, relative, comma separated]

Every file is given to `clang -H`, which prints the files it opens with a
dot per level: one dot is an include the file writes itself. Only includes
of files of the project are compared.
"""
import json, os, subprocess, sys
repo = os.path.abspath(sys.argv[1])
dirs = (sys.argv[2].split(',') if len(sys.argv) > 2 else []) + ['.']
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
files = [f for f in dump['files'] if f.rsplit('.', 1)[-1] in ('h', 'hpp', 'hh', 'hxx', 'c', 'cc', 'cpp', 'cxx')]
known = set(files)
ref, far, failed = set(), set(), 0
for f in files:
    lang = 'c' if f.endswith('.c') else 'c++'
    cmd = ['clang', '-H', '-fsyntax-only', '-x', lang, '-w'] + (['-std=c++20'] if lang == 'c++' else []) + sum((['-I', os.path.join(repo, d)] for d in dirs), []) + [os.path.join(repo, f)]
    out = subprocess.run(cmd, capture_output=True, text=True, cwd=repo)
    got = False
    for line in out.stderr.splitlines():
        if line.startswith('. '):
            got = True
            target = os.path.relpath(os.path.realpath(os.path.join(repo, line[2:].strip())), repo)
            if target in known and target != f: ref.add((f, target))
        elif line.startswith('..'):
            target = os.path.relpath(os.path.realpath(os.path.join(repo, line.lstrip('.').strip())), repo)
            if target in known and target != f: far.add((f, target))
    if not got and out.returncode != 0: failed += 1
ours = {(a, b) for a in files for b in dump['imports'].get(a, []) if b in known and a != b}
both = ref & ours
print(f"{len(files)} files ({failed} clang could not open); clang {len(ref)}, here {len(ours)}, both {len(both)}; of clang's read here {len(both)/max(1,len(ref)):.1%}, of ours confirmed {len(both)/max(1,len(ours)):.1%}")
through = (ours - ref) & far
print(f"   besides: {len(through)} to a file clang reaches through other includes (a type used, declared further), {len(ours - ref - far)} to a file it does not reach")
for a, b in sorted(ref - ours)[:int(os.environ.get('N', 6))]: print(f"   missed  {a} -> {b}")
for a, b in sorted(ours - ref - far)[:int(os.environ.get('N', 6))]: print(f"   extra   {a} -> {b}")
