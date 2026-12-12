"""Compare the layers archdump reads with the layers a project declares for
deptrac: which dependencies its rules allow, and which we say run against
the layers."""
import json, os, re, subprocess, sys, tempfile, yaml
repo = sys.argv[1]; cfg_file = sys.argv[2] if len(sys.argv) > 2 else 'deptrac.yaml'
deptrac = os.environ['DEPTRAC']
cfg = yaml.safe_load(open(os.path.join(repo, cfg_file)))
cfg = cfg.get('deptrac') or cfg.get('parameters')
layers = [l['name'] for l in cfg['layers']]
rules = {}
for a, bs in (cfg.get('ruleset') or {}).items(): rules[a] = [b for b in (bs or [])]
def allowed_from(a, seen=None):
    out, seen = set(), seen or set()
    for b in rules.get(a, []):
        t = b.lstrip('+')
        out.add(t)
        if b.startswith('+') and t not in seen: out |= allowed_from(t, seen | {a})
    return out
allowed = {a: allowed_from(a) for a in layers}
dump0 = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
php = [f for f in dump0['files'] if f.endswith('.php')]
truth = json.loads(subprocess.run(['php', '-d', 'memory_limit=4G', os.path.join(os.path.dirname(__file__), 'php_truth.php'), os.environ['PHPREF'], repo], input='\n'.join(php), capture_output=True, text=True, check=True).stdout)
declares = truth['declares']
of = {}
for layer in layers:
    out = subprocess.run([deptrac, 'debug:layer', f'--config-file={cfg_file}', layer], cwd=repo, capture_output=True, text=True).stdout
    for line in out.splitlines():
        m = re.match(r'^\s+(\S+)\s+(class-like|function|file)\s*$', line)
        if not m: continue
        f = declares.get(m.group(1).lower())
        if f and f not in of: of[f] = layer
groups = tempfile.NamedTemporaryFile('w', suffix='.json', delete=False); json.dump(of, groups); groups.close()
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], '-groups', groups.name, repo], capture_output=True, text=True, check=True).stdout)
level = {n['id']: n['level'] for n in dump['nodes']}
ok = ok_flag = no = no_flag = 0; notes = []; mutual = set()
for e in dump['edges'] or []:
    a, b, n = e['from'], e['to'], e['imports']
    if b in allowed.get(a, ()):
        ok += n
        if e['back']:
            ok_flag += n
            both = a in allowed.get(b, ())
            notes.append(f"    flagged though allowed: {a} -> {b} ({n} imports){' (the rules allow both ways)' if both else ''}")
    else:
        no += n
        if e['back']: no_flag += n
        else: notes.append(f"    not allowed by the rules, not flagged: {a} -> {b} ({n} imports)")
print(f"{os.path.basename(repo)}: {len(layers)} declared layers, {len(of)} files placed, {len(dump['edges'] or [])} dependencies between layers")
print(f"  imports the rules allow: {ok}, of which we flag {ok_flag}; imports the rules do not allow: {no}, of which we flag {no_flag}")
for n in notes[:int(os.environ.get('N', 10))]: print(n)
