"""Compare the cognitive complexity cogdump scores with gocognit's, function by function."""
import json, os, subprocess, sys, collections
repo = sys.argv[1]
ref = json.loads(subprocess.run([os.environ['GOCOGNIT'], '-json', repo], capture_output=True, text=True).stdout)
ours = json.loads(subprocess.run([os.environ['COGDUMP'], repo], capture_output=True, text=True, check=True).stdout)
r = {(os.path.relpath(x['Pos']['Filename'], repo), x['Pos']['Line']): (x['FuncName'], x['Complexity']) for x in ref}
o = {(x['file'], x['line']): (x['name'], x['score']) for x in ours}
both = set(r) & set(o)
same = [k for k in both if r[k][1] == o[k][1]]
diff = sorted((k for k in both if r[k][1] != o[k][1]), key=lambda k: -abs(r[k][1] - o[k][1]))
print(f"{os.path.basename(repo)}: functions gocognit {len(r)}, ours {len(o)}, matched {len(both)}; same score {len(same)} ({len(same)/max(1,len(both)):.3f}); ours higher {sum(o[k][1] > r[k][1] for k in diff)}, lower {sum(o[k][1] < r[k][1] for k in diff)}")
print(f"  sum of scores: gocognit {sum(r[k][1] for k in both)}, ours {sum(o[k][1] for k in both)}")
for k in diff[:int(os.environ.get('N', 10))]: print(f"   {k[0]}:{k[1]} {r[k][0]}: gocognit {r[k][1]}, ours {o[k][1]}")
