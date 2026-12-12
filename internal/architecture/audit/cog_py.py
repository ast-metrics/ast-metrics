"""Compare the cognitive complexity cogdump scores with complexipy's, function by function."""
import json, os, subprocess, sys, tempfile
repo, sub = sys.argv[1], sys.argv[2]
out = tempfile.NamedTemporaryFile(suffix='.json', delete=False).name
subprocess.run([os.environ['COMPLEXIPY'], os.path.join(repo, sub), '--output-format', 'json', '--output', out], capture_output=True, text=True)
ref = {}
for x in json.load(open(out)):
    ref[(os.path.relpath(os.path.join(repo, sub, x['path']) if not os.path.isabs(x['path']) else x['path'], repo), x['function_name'].split('::')[-1])] = x['complexity']
ours = {}
for x in json.loads(subprocess.run([os.environ['COGDUMP'], repo], capture_output=True, text=True, check=True).stdout):
    if x['file'].startswith(sub) and x['file'].endswith('.py'): ours.setdefault((x['file'], x['name']), []).append(x['score'])
ours = {k: v[0] for k, v in ours.items() if len(v) == 1}
both = set(ref) & set(ours)
same = [k for k in both if ref[k] == ours[k]]
diff = sorted((k for k in both if ref[k] != ours[k]), key=lambda k: -abs(ref[k] - ours[k]))
print(f"{os.path.basename(repo)}: functions complexipy {len(ref)}, matched by name {len(both)}; same score {len(same)} ({len(same)/max(1,len(both)):.3f}); ours higher {sum(ours[k] > ref[k] for k in diff)}, lower {sum(ours[k] < ref[k] for k in diff)}; sums {sum(ref[k] for k in both)} / {sum(ours[k] for k in both)}")
for k in diff[:int(os.environ.get('N', 8))]: print(f"   {k[0]} {k[1]}: complexipy {ref[k]}, ours {ours[k]}")
