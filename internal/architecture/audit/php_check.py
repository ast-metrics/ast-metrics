"""Check the PHP dependencies archdump reads against nikic/php-parser."""
import json, os, subprocess, sys
repo = sys.argv[1]
dump = json.loads(subprocess.run([os.environ['ARCHDUMP'], repo], capture_output=True, text=True, check=True).stdout)
php = [f for f in dump['files'] if f.endswith('.php')]
truth = json.loads(subprocess.run(['php', '-d', 'memory_limit=4G', os.path.join(os.path.dirname(__file__), 'php_truth.php'), os.environ['PHPREF'], repo], input='\n'.join(php), capture_output=True, text=True, check=True).stdout)
files = set(php)
used, imported = {tuple(e) for e in truth['used']}, {tuple(e) for e in truth['imported']}
ours = {(a, b) for a, t in dump['imports'].items() if a in files for b in t if b in files and a != b}
allowed = used | imported
print(f"{os.path.basename(repo)}: files {len(files)}, class names declared twice {truth['ambiguous']}")
print(f"  classes a file names: found {len(ours & used)}/{len(used)} ({len(ours & used)/max(1,len(used)):.3f}); imported but never named: found {len(ours & (imported - used))}/{len(imported - used)}")
print(f"  ours {len(ours)}, of which nothing names {len(ours - allowed)} (precision {len(ours & allowed)/max(1,len(ours)):.3f})")
n = int(os.environ.get('N', 8))
for a, b in sorted(used - ours)[:n]: print('   missed', a, '->', b)
for a, b in sorted(ours - allowed)[:n]: print('   wrong ', a, '->', b)
