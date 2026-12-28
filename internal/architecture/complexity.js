function setupScores(){
  const view=byId('complexity');
  const table=view?.querySelector('.score-table');
  if(!table) return;
  const foot=view.querySelector('.score-foot'), more=foot.querySelector('button');
  const query=view.querySelector('input'), directions=view.querySelectorAll('.score-filters button');
  const metrics=view.querySelectorAll('.segments button');
  const rows=Array.from(table.children,element=>({
    element, title:(element.querySelector('.score-name').textContent+' '+element.querySelector('.score-path').textContent).toLowerCase(),
    bars:element.querySelectorAll('rect'), value:element.querySelector('.score-value'),
    delta:element.querySelector('.score-delta')
  }));
  const initial=rows.slice();
  let filter='',limit=20,measure='cognitive';
  function explain(row,open){
    const box=row.element.querySelector('.score-reasons'), toggle=row.element.querySelector('.explain');
    box.hidden=!open;
    toggle.setAttribute('aria-expanded',String(open));
    toggle.textContent=open?'Hide explanation':'Explain score';
    if(!open) return;
    box.replaceChildren();
    const item=JSON.parse(row.element.querySelector('script').textContent);
    function make(parent,tag,text,cls){
      const el=document.createElement(tag);
      if(text)el.textContent=text;
      if(cls)el.className=cls;
      parent.append(el);
      return el;
    }
    const pair=make(box,'div',null,'reason-pair');
    let largest=0, line=0, nested=false;
    for(const side of ['Before','After']){
      const panel=make(pair,'section'), score=item[side];
      make(panel,'h3',side+' · '+(score?score[measure==='cognitive'?'Cognitive':'Cyclomatic']:'No match'));
      if(!score) continue;
      const steps=(measure==='cognitive'?score.Steps:score.Branches)||[];
      if(!steps.length)make(panel,'p','No points in this function.');
      for(const step of steps){
        const lineItem=make(panel,'p'), points=step.Points||1;
        make(lineItem,'code','L'+step.Line);
        make(lineItem,'i').style.width=Math.min(24,points*4)+'%';
        const depth=points>1 && step.Kind!=='Boolean sequence';
        make(lineItem,'span',step.Kind+(depth?' · nesting +'+(points-1):''));
        make(lineItem,'b','+'+points);
        if(side==='After' && step.Kind!=='Function entry' && points>largest){largest=points;line=step.Line;nested=depth}
      }
    }
    if(line && ['up','new'].includes(row.direction)){
      const message=nested?'Could a guard clause remove a nesting level?':measure==='cyclomatic'?'Check the boundary cases on each branch.':'Check whether these conditions can be simplified.';
      make(box,'p','Review line '+line+'. '+message+' Run the related tests, then compare again against the same base.','hint');
    }
    const link=make(box,'a','Link to this score');
    link.href='#complexity-'+initial.indexOf(row)+'-'+measure;
    shareScore(box,item,measure,line);
  }
  for(const row of rows){
    const btn=row.element.querySelector('.explain');
    btn.hidden=false;
    btn.onclick=()=>explain(row,btn.getAttribute('aria-expanded')!=='true');
  }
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
    measure=metric;
    const cc=metric==='cyclomatic';
    for(const btn of metrics) btn.setAttribute('aria-pressed',String(btn.dataset.metric===metric));
    byId('measure-info').textContent=cc?
      'Cyclomatic complexity starts at 1 per function. Each decision, including a short-circuit boolean operator, adds one path.':
      'Cognitive complexity reflects how difficult control flow is to follow. Nested decisions add more than flat ones.';
    let max=1;
    const counts={up:0,down:0,new:0,gone:0};
    for(const row of rows){
      if(!row.element.querySelector('.score-reasons').hidden) explain(row,false);
      const data=row.element.dataset;
      const before=cc?data.oldCc:data.old, after=cc?data.nowCc:data.now;
      const delta=Number(after)-Number(before);
      const dir=before===undefined?'new':after===undefined?'gone':delta>0?'up':delta<0?'down':'';
      row.direction=dir;
      row.element.dataset.direction=dir;
      if(!dir){row.rank=0;continue;}
      counts[dir]++;
      row.rank=dir==='up'||dir==='down'?Math.abs(delta):Number(after??before);
      row.scores=[Number(before||0),Number(after||0)];
      max=Math.max(max,...row.scores);
      row.value.textContent=(before??'—')+' → '+(after??'—');
      row.delta.textContent=dir==='new'?'New':dir==='gone'?'Removed':(delta>0?'+':'')+delta;
      row.delta.hidden=row.element.querySelector('.bars').hidden=false;
    }
    for(const btn of directions) btn.querySelector('b').textContent=counts[btn.dataset.direction];
    // What got harder comes first: a large decrease is often code that moved.
    const order=['up','new','down','gone',''];
    rows.sort((a,b)=>order.indexOf(a.direction)-order.indexOf(b.direction)||(b.rank||0)-(a.rank||0)||a.title.localeCompare(b.title));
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
  function restore(){
    const match=/^#complexity-(\d+)-(cognitive|cyclomatic)$/.exec(location.hash);
    if(!match) return;
    const row=initial[Number(match[1])];
    if(!row) return;
    query.value='';
    select(match[2]);
    limit=Math.max(limit,rows.indexOf(row)+1);
    show();
    if(!row.direction) return;
    explain(row,true);
    row.element.scrollIntoView({block:'center'});
  }
  select('cognitive');
  window.addEventListener('hashchange',restore);
  restore();
  view.querySelector('.score-tools').hidden=view.querySelector('.segments').hidden=foot.hidden=false;
}
setupScores();
