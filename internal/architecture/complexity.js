function setupScores(){
  const view=byId('complexity');
  const table=view?.querySelector('.score-table');
  if(!table) return;
  const foot=view.querySelector('.score-foot'), more=foot.querySelector('button');
  const query=view.querySelector('input'), directions=view.querySelectorAll('.score-filters button');
  const metrics=view.querySelectorAll('.segments button');
  const rows=Array.from(table.children,element=>({
    element, title:element.firstElementChild.textContent.toLowerCase(),
    bars:element.querySelectorAll('rect'), value:element.querySelector('.score-value'),
    delta:element.querySelector('.score-delta')
  }));
  let filter='',limit=20;
  function show(){
    const text=query.value.trim().toLowerCase();
    let matches=0;
    for(const row of rows){
      const visible=row.direction && (!filter||row.direction===filter) && row.title.includes(text);
      row.element.hidden=!visible || ++matches>limit;
    }
    for(const btn of directions) btn.setAttribute('aria-pressed',String(filter===btn.dataset.direction));
    foot.querySelector('output').textContent=matches?'Showing '+Math.min(limit,matches)+' of '+matches+' changes':'No matching changes for this measure.';
    more.hidden=matches<=limit;
  }
  function select(metric){
    const cc=metric==='cyclomatic';
    for(const btn of metrics) btn.setAttribute('aria-pressed',String(btn.dataset.metric===metric));
    byId('measure-info').textContent=cc?
      'Cyclomatic complexity starts at 1 per function. Each decision, including a short-circuit boolean operator, adds one path.':
      'Cognitive complexity reflects how difficult control flow is to follow. Nested decisions add more than flat ones.';
    let max=1;
    const counts={up:0,down:0,new:0,gone:0};
    for(const row of rows){
      const data=row.element.dataset;
      const before=cc?data.oldCc:data.old, after=cc?data.nowCc:data.now;
      const delta=Number(after)-Number(before);
      const dir=before===undefined?'new':after===undefined?'gone':delta>0?'up':delta<0?'down':'';
      row.direction=dir;
      row.element.dataset.direction=dir;
      if(!dir){row.rank=0;row.change=false;continue;}
      counts[dir]++;
      row.change=dir==='up'||dir==='down';
      row.rank=row.change?Math.abs(delta):Number(after??before);
      row.scores=[Number(before||0),Number(after||0)];
      max=Math.max(max,...row.scores);
      row.value.textContent=(before??'—')+' → '+(after??'—');
      row.delta.textContent=dir==='new'?'New':dir==='gone'?'Removed':(delta>0?'+':'')+delta;
      row.delta.hidden=row.element.querySelector('.bars').hidden=false;
    }
    for(const btn of directions) btn.querySelector('b').textContent=counts[btn.dataset.direction];
    rows.sort((a,b)=>Number(!!b.change)-Number(!!a.change)||(b.rank||0)-(a.rank||0)||a.title.localeCompare(b.title));
    for(const row of rows){
      if(row.direction)row.bars.forEach((rect,i)=>rect.setAttribute('width',(row.scores[i]*100/max)+'%'));
      table.append(row.element);
    }
    filter='';limit=20;show();
  }
  for(const btn of metrics) btn.onclick=()=>select(btn.dataset.metric);
  for(const btn of directions) btn.onclick=()=>{
    filter=filter===btn.dataset.direction?'':btn.dataset.direction;
    limit=20;show();
  };
  query.oninput=()=>{limit=20;show()};
  byId('all-scores').onclick=()=>{filter='';query.value='';limit=20;show()};
  more.onclick=()=>{limit+=20;show()};
  select('cognitive');
  view.querySelector('.score-tools').hidden=view.querySelector('.segments').hidden=foot.hidden=false;
}
setupScores();
