"""Check the lines counted as rewritten within two weeks against git blame.

    ARCHDUMP=... python3 rework_blame.py <repo>

The count follows a line by what it says. git blame follows it by where it
stands, through the real history: for every line a commit of the last year
removes, it names the commit that wrote it. The rules are otherwise the
same: lines that say something, not moved by the commit, written more than
two weeks ago, in a file of the model.
"""
import collections, json, os, re, subprocess, sys, time
repo = os.path.abspath(sys.argv[1]); now = int(time.time()); SOON = 14 * 86400; limit = now - SOON
git = lambda *a: subprocess.run(['git', '-C', repo] + list(a), capture_output=True).stdout.decode('utf-8', 'replace')
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], '-rework', str(now), repo], capture_output=True, text=True, check=True).stdout)
model = set(dump['model']); ours = dump.get('rework') or {}
IMPORT = ('import ', 'from ', 'use ', 'using ', '#include', 'require', 'package ', 'namespace ', 'extern crate', 'mod ', 'export * from', 'export {')
def quoted(l):
    if l.endswith(','): l = l[:-1]
    if len(l) < 2 or l[-1] not in '"\'`': return False
    q = l[-1]; o = l.index(q)
    if o == len(l) - 1 or q in l[o + 1:-1]: return False
    return all(c.isascii() and (c.isalnum() or c in '_. ') for c in l[:o])
def says(l):
    if len(l.encode()) < 2: return False
    if l.startswith(('//', '*', '/*', '"""', '<!--')) or l.startswith('#') and not l.startswith('#['): return False
    if l.startswith(IMPORT) or quoted(l): return False
    return sum(1 for c in l if c.isascii() and c.isalnum()) >= 4
since = now - 365 * 86400
commits = [l.split() for l in git('log', f'--since={since}', '--no-merges', '--reverse', '--format=%H %at').splitlines()]
when = {}
hunk = re.compile(r'^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@')
rewritten = collections.Counter(); blames = 0
for sha, at in commits:
    at = int(at)
    patch = git('show', '-M', '--no-color', '--no-ext-diff', '-U0', '--format=', sha)
    old = new = None; ranges = []; added = collections.Counter()
    for line in patch.split('\n'):
        if line.startswith('diff --git'): old = new = None; inh = False
        elif line.startswith('@@ '):
            inh = True; m = hunk.match(line)
            if m and old and int(m[2] or 1) > 0: ranges.append((old, new, int(m[1]), int(m[2] or 1)))
        elif not inh and line.startswith('rename from '): old = line[12:]
        elif not inh and line.startswith('rename to '):
            new = line[10:]
            # The file goes on under its new name, with what was counted.
            if old in rewritten: rewritten[new] += rewritten.pop(old)
        elif not inh and line.startswith('--- a/'): old = line[6:]
        elif not inh and line.startswith('+++ b/'): new = line[6:]
        elif inh and line.startswith('+') and says(line[1:].strip()): added[line[1:].strip()] += 1
    for old, new, a, b in ranges:
        name = new or old
        out = git('blame', '--line-porcelain', '-L', f'{a},+{b}', sha + '^', '--', old); blames += 1
        born = None
        for l in out.split('\n'):
            if l.startswith('author-time '): born = int(l[12:])
            elif l.startswith('\t'):
                text = l[1:].strip()
                if not says(text): continue
                if added[text] > 0: added[text] -= 1; continue
                if born is not None and since <= born <= limit and 0 <= at - born <= SOON: rewritten[name] += 1
mine = sum(c['rewritten'] for c in ours.values()); written = sum(c['written'] for c in ours.values())
ref = sum(n for f, n in rewritten.items() if f in model)
print(f"{len(commits)} commits, {blames} blames; written {written}; rewritten within two weeks: here {mine} ({100*mine/max(1,written):.1f}%), git blame {ref} ({100*ref/max(1,written):.1f}%)")
diff = sorted(((abs(ours.get(f, {}).get('rewritten', 0) - rewritten.get(f, 0)), f) for f in set(ours) | (set(rewritten) & model)), reverse=True)
for d, f in diff[:int(os.environ.get('N', 5))]:
    if d: print(f"   {f}: here {ours.get(f, {}).get('rewritten', 0)}, blame {rewritten.get(f, 0)}")
