// Reuse the exact two diagrams, including their markers and node positions.
// Only the selected change is included. No report script or file list is copied
// from the rest of the page.
function saveComparison(card) {
  const ns='http://www.w3.org/2000/svg';
  const svg=document.createElementNS(ns,'svg');
  function add(tag,attrs,text){
    const node=document.createElementNS(ns,tag);
    for(const [key,value] of Object.entries(attrs)) node.setAttribute(key,value);
    if(text!==undefined) node.textContent=text;
    svg.append(node);
    return node;
  }
  const diagrams=Array.from(card.querySelectorAll('.diagram'));
  const height=Math.max(...diagrams.map(d=>d.viewBox.baseVal.height))+166;
  svg.setAttribute('width',1000);
  svg.setAttribute('height',height);
  svg.setAttribute('viewBox','0 0 1000 '+height);
  const title=card.querySelector('h2').textContent;
  add('title',{},title);
  const colors=getComputedStyle(card);
  for(const name of ['--ink','--tone','--fill','--accent']) svg.style.setProperty(name,colors.getPropertyValue(name));
  svg.append(document.querySelector('defs').cloneNode(true));
  add('style',{},document.getElementById('diagram-style').textContent);
  add('rect',{width:1000,height,rx:22,fill:'#f8fafc'});
  function label(x,y,size,fill,text){
    add('text',{x,y,fill,'font-family':'system-ui,sans-serif','font-size':size,'font-weight':650},text);
  }
  add('image',{x:24,y:3,width:88,height:44,href:document.querySelector('.brand img').src});
  label(128,32,15,colors.getPropertyValue('--tone'),card.querySelector('.tag').textContent);
  const letters=Array.from(title);
  label(30,72,24,'#0f172a',letters.length>62?letters.slice(0,61).join('')+'…':title);
  diagrams.forEach((source,i)=>{
    const x=24+i*484;
    add('rect',{x,y:99,width:468,height:height-120,rx:16,fill:i?'#eff6ff':'white',stroke:'#e2e8f0'});
    label(x+20,131,16,'#334155',source.getAttribute('aria-label'));
    const group=add('g',{class:'diagram',transform:'translate('+(x+9)+' 141)'});
    group.append(...Array.from(source.children,node=>node.cloneNode(true)));
  });
  const blob=new Blob([new XMLSerializer().serializeToString(svg)],{type:'image/svg+xml;charset=utf-8'});
  const link=document.createElement('a');
  link.href=URL.createObjectURL(blob);
  link.download='architecture-'+card.id+'.svg';
  link.click();
  setTimeout(()=>URL.revokeObjectURL(link.href),30000);
}
