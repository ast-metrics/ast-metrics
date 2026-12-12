"""Compare the components that change together, as the page tells them, with
code-maat's coupling analysis over the same commits and the same components."""
import csv, io, json, os, subprocess, sys, tempfile, time
page, repo = sys.argv[1], sys.argv[2]
s = open(page).read()
i = s.index('<script id="data" type="application/json">') + 42
d = json.loads(s[i:s.index('</script>', i)].replace('<\\/', '</'))
v = d['views'][d['home']]
labels = [n['label'] for n in v['nodes']]
ours = {}
for a, n in enumerate(v['nodes']):
    for t in n.get('together', []):
        ours[frozenset((labels[a], labels[t['with']]))] = (t['commits'], t['degree'])
since = time.strftime('%Y-%m-%d', time.gmtime(time.time() - 365 * 86400))
log = subprocess.run(['git', '-C', repo, 'log', '--no-merges', '--numstat', '--date=short', '--pretty=format:--%h--%ad--%aN', '--no-renames', f'--since={int(time.time()) - 365 * 86400}'], capture_output=True, text=True, check=True).stdout
tmp = tempfile.mkdtemp()
open(f'{tmp}/log', 'w').write(log)
open(f'{tmp}/groups', 'w').write(''.join(f'{l} => {l}\n' for l in labels if '*' not in l))
out = subprocess.run(['java', '-jar', os.environ['CODEMAAT'], '-l', f'{tmp}/log', '-c', 'git2', '-a', 'coupling', '-g', f'{tmp}/groups'], capture_output=True, text=True)
ref = {}
rows = list(csv.DictReader(io.StringIO(out.stdout)))
for r in rows:
    if 'degree' not in r: print(r); break
    ref[frozenset((r['entity'], r['coupled']))] = (int(r['average-revs']), int(r['degree']))
print(f"{os.path.basename(repo)}: code-maat {len(ref)} pairs, ours {len(ours)}; in both {len(set(ref) & set(ours))}")
for k in sorted(set(ref) | set(ours), key=lambda k: sorted(k)):
    print(f"   {' + '.join(sorted(k)):<40} code-maat {ref.get(k, '-')}  ours {ours.get(k, '-')}")
if not rows: print(out.stdout[:300], out.stderr[:300])
