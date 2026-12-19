// Connect views by exact repository path. Never use a basename to join
// modules (two packages may both contain index.ts).
function linkReviewViews(){
  const hints=new Map(), scores=new Map(), changes=new Map();
  document.querySelectorAll('.history-group').forEach((group,i)=>{
    hints.set(group.dataset.source,'#watch-'+i+'-0');
  });
  document.querySelectorAll('article .evidence').forEach(line=>{
    const file=line.querySelector('code').textContent;
    if(!changes.has(file)) changes.set(file,'#'+line.closest('article').id);
  });
  // Prefer a change to an existing function over an unmatched declaration.
  document.querySelectorAll('.score-row').forEach(row=>{
    const data=row.dataset;
    const matched=data.old!==undefined && data.now!==undefined;
    const cognitive=data.old!==data.now;
    const score=Math.abs(cognitive?Number(data.now||0)-Number(data.old||0):Number(data.nowCc)-Number(data.oldCc));
    const previous=scores.get(data.file);
    if(previous && (previous.matched&&!matched || previous.matched===matched && previous.score>=score)) return;
    scores.set(data.file,{matched,score,hash:'#complexity-'+data.index+(cognitive?'-cognitive':'-cyclomatic')});
  });
  function add(host,href,text){
    if(!href) return;
    const link=document.createElement('a');
    link.className='related';
    link.href=href;
    link.textContent=text+' ↗';
    host.append(link);
  }
  document.querySelectorAll('article .evidence').forEach(line=>{
    const file=line.querySelector('code').textContent;
    add(line,hints.get(file),'Review hints');
    add(line,scores.get(file)?.hash,'Complexity');
  });
  document.querySelectorAll('.finding-file[data-file]').forEach(group=>{
    const host=group.firstElementChild, file=group.dataset.file;
    add(host,changes.get(file),'Architecture');
    add(host,scores.get(file)?.hash,'Complexity');
    add(host,hints.get(file),'Review hints');
  });
  document.querySelectorAll('.history-group').forEach(group=>{
    const host=group.querySelector('.origin'), file=group.dataset.source;
    add(host,changes.get(file),'Architecture');
    add(host,scores.get(file)?.hash,'Complexity');
  });
  document.querySelectorAll('.score-row').forEach(row=>{
    const host=row.firstElementChild, file=row.dataset.file;
    add(host,changes.get(file),'Architecture');
    add(host,hints.get(file),'Review hints');
  });
}
