"""Compare the cognitive complexity cogdump scores with SonarSource's ESLint rule, function by function."""
import json, os, re, subprocess, sys
repo, sub = sys.argv[1], sys.argv[2]
tool = os.environ['ESLINTDIR']
out = subprocess.run(['node', os.path.join(tool, 'node_modules/eslint/bin/eslint.js'), '--no-config-lookup', '-c', os.path.join(tool, 'eslint.config.mjs'), '--no-warn-ignored', '-f', 'json', sub], cwd=repo, capture_output=True, text=True).stdout
ref = {}
for f in json.loads(out):
    for m in f['messages']:
        g = re.search(r'from (\d+) to', m.get('message', ''))
        if g and m.get('ruleId') == 'sonarjs/cognitive-complexity': ref[(os.path.relpath(f['filePath'], repo), m['line'])] = int(g.group(1))
ours = {(x['file'], x['line']): (x['name'], x['score']) for x in json.loads(subprocess.run([os.environ['COGDUMP'], repo], capture_output=True, text=True, check=True).stdout) if x['file'].startswith(sub)}
both = set(ref) & set(ours)
same = [k for k in both if ref[k] == ours[k][1]]
diff = sorted((k for k in both if ref[k] != ours[k][1]), key=lambda k: -abs(ref[k] - ours[k][1]))
zero_missing = [k for k in ours if k not in ref and ours[k][1] > 0]
print(f"{os.path.basename(repo)}: functions Sonar scores above 0: {len(ref)}, matched by line {len(both)}; same score {len(same)} ({len(same)/max(1,len(both)):.3f}); ours higher {sum(ours[k][1] > ref[k] for k in diff)}, lower {sum(ours[k][1] < ref[k] for k in diff)}")
print(f"  sum over matched: Sonar {sum(ref[k] for k in both)}, ours {sum(ours[k][1] for k in both)}; ours above 0 where Sonar reports nothing: {len(zero_missing)}; Sonar's not matched: {len(set(ref) - both)}")
for k in diff[:int(os.environ.get('N', 8))]: print(f"   {k[0]}:{k[1]} {ours[k][0]}: Sonar {ref[k]}, ours {ours[k][1]}")
for k in sorted(set(ref) - both)[:4]: print(f"   unmatched {k[0]}:{k[1]} Sonar {ref[k]}")
# Sonar's JavaScript analyzer folds a nested function into the one around it
# when that one branches itself, and reports it apart otherwise; cogdump scores
# every function on its own. Summed per file, the two attributions meet.
import collections
fr, fo = collections.Counter(), collections.Counter()
for k, v in ref.items(): fr[k[0]] += v
for k, v in ours.items(): fo[k[0]] += v[1]
files = set(fr) | set(fo)
same_files = sum(fr[f] == fo[f] for f in files)
print(f"  per file: {same_files}/{len(files)} same total ({same_files/max(1,len(files)):.3f}); all functions: Sonar {sum(fr.values())}, ours {sum(fo.values())} ({(sum(fo.values())-sum(fr.values()))/max(1,sum(fr.values()))*100:+.1f}%)")
for f in sorted(files, key=lambda f: -abs(fr[f]-fo[f]))[:5]: print(f"   {f}: Sonar {fr[f]}, ours {fo[f]}")
