function setupHistory(){
  const tabs=byId('views'), report=byId('architecture'), watch=byId('watch');
  if(!watch) return;
  const groups=Array.from(watch.querySelectorAll('.history-group'));
  const source=byId('source');
  for(const proof of watch.querySelectorAll('.proof')) shareHint(proof);
  tabs.hidden=false;
  // A review opens on its findings. Otherwise, open on what changed when the
  // architecture did not.
  const findings=byId('findings');
  if(!findings && !location.hash && !report.querySelector('article') && byId('complexity')?.querySelector('.score-row')){
    try { history.replaceState(null,'','#complexity'); } catch { /* sandboxed preview */ }
  }
  if(source){
    source.hidden=false;
    source.onchange=()=>navigate('#watch-'+source.value+'-0');
  }
  watch.addEventListener('click',async e=>{
    const button=e.target.closest('button');
    if(!button||button.classList.contains('share-evidence')) return;
    const proof=button.closest('.proof'), inspect=proof.querySelector('.inspect');
    const command=inspect.querySelector('code');
    if(button.dataset.commit){
      proof.querySelectorAll('.strip button').forEach(b=>b.setAttribute('aria-pressed',String(b===button)));
      inspect.hidden=false;
      command.textContent='git show --stat '+button.dataset.commit;
      inspect.querySelector('button').textContent='Copy command';
      return;
    }
    try{
      await navigator.clipboard.writeText(command.textContent);
      button.textContent='Copied';
    }catch{
      const range=document.createRange();
      range.selectNodeContents(command);
      window.getSelection().removeAllRanges();
      window.getSelection().addRange(range);
      button.textContent='Command selected';
    }
  });
  function draw(){
    const group=groups.find(g=>!g.hidden);
    if(watch.hidden||!group) return;
    const svg=group.querySelector('.paths'), bounds=svg.getBoundingClientRect();
    if(!bounds.width) return;
    svg.replaceChildren();
    for(const node of group.querySelectorAll('.candidate')){
      const rect=node.getBoundingClientRect(), end=rect.top-bounds.top+rect.height/2;
      const path=document.createElementNS(svg.namespaceURI,'path');
      const x=bounds.width,y=bounds.height/2;
      path.setAttribute('d','M0 '+y+' C'+x*.55+' '+y+' '+x*.45+' '+end+' '+x+' '+end);
      path.setAttribute('stroke-width',String(2+Number(node.dataset.percent)/18));
      if(node.hasAttribute('aria-current')) path.classList.add('chosen');
      svg.append(path);
    }
  }
  function display(){
    const match=/^#watch(?:-(\d+)-(\d+))?$/.exec(location.hash);
    const scores=byId('complexity'), complexity=scores && /^#complexity(?:-\d+-(?:cognitive|cyclomatic))?$/.test(location.hash);
    if(scores) scores.hidden=!complexity;
    const review=findings && (!location.hash||location.hash==='#findings');
    if(findings) findings.hidden=!review;
    report.hidden=!!match||!!complexity||!!review;
    watch.hidden=!match;
    const active=match?'#watch':complexity?'#complexity':review?'#findings':'#architecture';
    tabs.querySelectorAll('a').forEach(a=>a.hash===active?a.setAttribute('aria-current','page'):a.removeAttribute('aria-current'));
    if(!match||!groups.length) return;
    const index=groups[Number(match[1])]?Number(match[1]):0;
    groups.forEach((g,i)=>g.hidden=i!==index);
    if(source) source.value=String(index);
    const group=groups[index], proofs=group.querySelectorAll('.proof');
    const chosen=proofs[Number(match[2])]?Number(match[2]):0;
    proofs.forEach((p,i)=>p.hidden=i!==chosen);
    group.querySelectorAll('.candidate').forEach((a,i)=>i===chosen?a.setAttribute('aria-current','true'):a.removeAttribute('aria-current'));
    draw();
  }
  function navigate(hash){
    try {history.pushState(null,'',hash)} catch {location.hash=hash}
    display();
  }
  for(const a of document.querySelectorAll('#views a,.also a,.candidate')){
    a.onclick=e=>{
      if(e.metaKey||e.ctrlKey||e.shiftKey||e.altKey) return;
      e.preventDefault();
      navigate(a.hash);
    };
  }
  window.addEventListener('hashchange',()=>{
    display();
    if(!watch.hidden) tabs.scrollIntoView({block:'nearest'});
  });
  window.addEventListener('resize',draw);
  display();
}
setupHistory();
