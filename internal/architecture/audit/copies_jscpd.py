"""Compare, line by line, the copies read here with the clones jscpd finds.

    ARCHDUMP=... python3 copies_jscpd.py <repo> <jscpd-report.json> [prefix of the paths jscpd was run on]

jscpd counts every line of a clone, blank lines and comments included: only
the lines that are in the map and say something can be compared, so the
lines jscpd names are kept when they are lines that could have been marked
here (the lines of files of the map), and a line is said to say something
when it holds four letters or digits.
"""
import json, os, re, subprocess, sys
repo, report = sys.argv[1], sys.argv[2]
prefix = sys.argv[3] if len(sys.argv) > 3 else ''
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], '-copies', repo], capture_output=True, text=True, check=True).stdout)
ours = {(f, n) for f, lines in dump.get('copies', {}).items() for n in lines}
files = set(dump['files'])
theirs = set()
for d in json.load(open(report))['duplicates']:
    for side in ('firstFile', 'secondFile'):
        name = os.path.normpath(os.path.join(prefix, d[side]['name']))
        if name in files:
            for n in range(d[side]['start'], d[side]['end'] + 1): theirs.add((name, n))
texts = {}
def says(f, n):
    if f not in texts:
        try: texts[f] = open(os.path.join(repo, f), errors='replace').read().split('\n')
        except OSError: texts[f] = []
    line = texts[f][n - 1].strip() if n <= len(texts[f]) else ''
    if re.match(r'(//|\*|/\*|import |from |use |export \{|export \* from|package |#(?!\[))', line): return False
    return len(re.findall(r'[A-Za-z0-9]', line)) >= 4
theirs = {x for x in theirs if says(*x)}
both = ours & theirs
print(f"lines that say something: jscpd {len(theirs)}, here {len(ours)}, both {len(both)}; of jscpd's found here {len(both)/max(1,len(theirs)):.1%}, of ours found by jscpd {len(both)/max(1,len(ours)):.1%}")
def show(label, lines):
    by = {}
    for f, n in lines: by.setdefault(f, []).append(n)
    for f, ns in sorted(by.items(), key=lambda x: -len(x[1]))[:int(os.environ.get('N', 4))]:
        ns.sort(); print(f"   {label} {f}: {len(ns)} lines, e.g. {ns[:3]}")
show('only jscpd', theirs - ours); show('only here ', ours - theirs)
