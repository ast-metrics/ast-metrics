import re,json,sys
s=open(sys.argv[1]).read()
i=s.index('<script id="data" type="application/json">')+len('<script id="data" type="application/json">')
d=json.loads(s[i:s.index('</script>',i)].replace('<\\/','</'))
v=d['views'][d['home']]; print(v['meta'])
for n in v['nodes']:
    print(f"{n['label'][:22]:<22} files {n['files']:>4} surface {n.get('surface',0):>4} touches {n.get('touches',0):>3}% commits {n.get('commits',0):>4} authors {n.get('authors',0):>3} lead% {n.get('leadShare',0):>3} | {[(v['nodes'][t['with']]['label'],t['commits'],t['degree'],'import' if t.get('linked') else 'NO IMPORT') for t in n.get('together',[])]}")
