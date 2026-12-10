"""Compare the layers archdump reads with the layers a project declares for
import-linter: which way each dependency runs, and which are exceptions."""
import configparser, json, os, subprocess, sys, re
repo, src = sys.argv[1], sys.argv[2]
cfg_path = sys.argv[3] if len(sys.argv) > 3 else os.path.join(repo, '.importlinter')
base = os.path.join(repo, src) if src != '.' else repo
cfg = configparser.ConfigParser(inline_comment_prefixes=None, comment_prefixes=('#', ';'))
cfg.read(cfg_path)
def path_of(module):
    p = os.path.join(base, *module.split('.'))
    if os.path.isdir(p): return os.path.relpath(p, repo)
    if os.path.exists(p + '.py'): return os.path.relpath(p + '.py', repo)
    return None
total = dict(down=0, down_flagged=0, up=0, up_flagged=0, pairs=0, pairs_ok=0, contracts=0)
for section in cfg.sections():
    if cfg[section].get('type') != 'layers': continue
    containers = [c.strip() for c in cfg[section].get('containers', '').split('\n') if c.strip()] or ['']
    for container in containers:
        rank, sibling = {}, {}
        lines = [l.strip() for l in cfg[section]['layers'].split('\n') if l.strip() and not l.strip().startswith('#')]
        for i, line in enumerate(lines):
            for name in re.split(r'[|:]', line):
                name = name.strip().strip('()')
                if not name: continue
                p = path_of((container + '.' + name) if container else name)
                if p: rank[p] = i
        if len(set(rank.values())) < 2: continue
        dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], '-cover', ','.join(sorted(rank)), repo], capture_output=True, text=True, check=True).stdout)
        level = {n['id']: n['level'] for n in dump['nodes']}
        c = dict(down=0, down_flagged=0, up=0, up_flagged=0, pairs=0, pairs_ok=0)
        notes = []
        for e in dump['edges'] or []:
            a, b = e['from'], e['to']
            if rank[a] == rank[b]: continue
            if rank[a] < rank[b]:
                c['down'] += e['imports']; c['pairs'] += 1
                if e['back']: c['down_flagged'] += e['imports']; notes.append(f"    flagged though declared: {a} -> {b} ({e['imports']})")
                if level[a] > level[b]: c['pairs_ok'] += 1
                else: notes.append(f"    order differs: {a} (level {level[a]}) should sit above {b} (level {level[b]})")
            else:
                c['up'] += e['imports']
                if e['back']: c['up_flagged'] += e['imports']
                else: notes.append(f"    declared exception not flagged: {a} -> {b} ({e['imports']})")
        name = section.split(':')[-1] + (f" [{container}]" if container and len(containers) > 1 else '')
        print(f"  {name}: {len(rank)} modules on {len(set(rank.values()))} layers; {c['pairs_ok']}/{c['pairs']} dependencies ordered as declared; imports down {c['down']} (flagged {c['down_flagged']}), up {c['up']} (flagged {c['up_flagged']})")
        for n in notes[:int(os.environ.get('N', 6))]: print(n)
        for k in c: total[k] += c[k]
        total['contracts'] += 1
t = total
print(f"{os.path.basename(repo)}: {t['contracts']} contracts, {t['pairs_ok']}/{t['pairs']} dependencies ordered as declared, {t['down_flagged']}/{t['down']} allowed imports flagged, {t['up_flagged']}/{t['up']} imports against the declared layers flagged")
