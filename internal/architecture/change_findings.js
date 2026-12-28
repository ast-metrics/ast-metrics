// Filter the review by severity and by text. Without JavaScript, the page
// lists everything.
function setupFindings(){
  const section=byId('findings'), tools=section?.querySelector('.score-tools');
  if(!tools) return;
  const search=tools.querySelector('input'), result=tools.querySelector('output');
  const buttons=Array.from(tools.querySelectorAll('button'));
  const files=Array.from(section.querySelectorAll('.finding-file[data-file]')).map(file=>({
    file, rows:Array.from(file.querySelectorAll('.finding')).map(row=>({row,text:(file.dataset.file+'\n'+row.textContent).toLowerCase()}))
  }));
  const total=files.reduce((n,f)=>n+f.rows.length,0);
  let severity='';
  function filter(){
    const query=search.value.trim().toLowerCase();
    let shown=0;
    for(const {file,rows} of files){
      let any=false;
      for(const {row,text} of rows){
        row.hidden=(severity!==''&&row.dataset.severity!==severity)||!text.includes(query);
        if(!row.hidden){ any=true; shown++; }
      }
      file.hidden=!any;
    }
    buttons.forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.severity===severity)));
    result.textContent=shown===total?'':shown?shown+' of '+total+' shown':'No matches. Clear the filters to see everything.';
  }
  buttons.forEach(b=>b.onclick=()=>{ severity=severity===b.dataset.severity?'':b.dataset.severity; filter(); });
  search.oninput=filter;
  tools.hidden=false;
  filter();
}
setupFindings();
