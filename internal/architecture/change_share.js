// Treat repository-controlled text as a Markdown code span, even if a
// filename contains backticks, line breaks or an image link.
function codeSpan(value){
  const text=String(value).replace(/[\r\n]/g,' ');
  const longest=(text.match(/`+/g)||[]).reduce((max,s)=>Math.max(max,s.length),0);
  const fence='`'.repeat(longest+1);
  return fence+' '+text+' '+fence;
}

function shareEvidence(host,label,markdown){
  const button=document.createElement('button');
  button.type='button';
  button.className='share-evidence';
  button.textContent=label;
  button.onclick=async()=>{
    try {
      await navigator.clipboard.writeText(markdown);
      button.textContent='Copied';
      setTimeout(()=>{button.textContent=label},2200);
    } catch {
      let area=host.querySelector('textarea');
      if(!area){
        area=document.createElement('textarea');
        area.readOnly=true;
        area.setAttribute('aria-label','Markdown for this change');
        host.append(area);
      }
      area.value=markdown;
      area.focus();
      area.select();
      button.textContent='Text selected';
    }
  };
  host.append(button);
}

function shareHint(proof){
  const source=proof.closest('.history-group').dataset.source;
  const {file,together,total}=proof.dataset;
  const examples=Array.from(proof.querySelectorAll('.both')).slice(0,3).map(el=>codeSpan(el.dataset.commit));
  let text='**Worth checking** '+codeSpan(file)+' is unchanged in this diff. It changed in '+together+' of the last '+total+
    ' sampled commits that touched '+codeSpan(source)+'. Does it still work with this change?';
  if(examples.length) text+='\n\nExamples from Git history · '+examples.join(', ');
  shareEvidence(proof,'Copy review hint',text);
}

function shareScore(box,item,measure,line){
  const metric=measure==='cognitive'?'Cognitive':'Cyclomatic';
  const position=item.After||item.Before;
  const where=item.File+':'+(line||position.Line);
  const before=item.Before?.[metric]??'—', after=item.After?.[metric]??'—';
  let text='**'+metric+' complexity** · '+codeSpan(item.Name)+' in '+codeSpan(where)+(item.After?'':' (base)')+' · '+before+' → '+after;
  const hint=box.querySelector('.hint');
  if(hint) text+='\n\n'+hint.textContent;
  shareEvidence(box,'Copy explanation',text);
}
