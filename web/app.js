"use strict";
const $ = id => document.getElementById(id);
const token = location.hash.slice(1) || sessionStorage.getItem('access');
if (token) sessionStorage.setItem('access', token);
history.replaceState(null, '', '/');

const paths = {
  folder:'M3 19V5h7l3 3h8v11z M3 11h18',
  power:'M12 2v10 M6 5a9 9 0 1 0 12 0',
  history:'M3 12a9 9 0 1 0 2-6L3 9m0-5v5h5m4-2v5l3 2',
  save:'M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4',
  scan:'M8 3H3v5m13-5h5v5M3 16v5h5m8 0h5v-5M4 12h16',
  shield:'M12 2l8 3v6q0 7-8 11Q4 18 4 11V5z M8 11l3 3 5-5',
  search:'M18 10a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0M16 16l5 5',
  close:'M5 5l14 14M5 19 19 5',arrow:'M3 12h17m-6-6 6 6-6 6',
  file:'M6 2h8l5 5v15H5V2zM13 2v6h6M9 12h6M9 16h4',
  rewrite:'M4 8h16l-4-4M20 16H4l4 4',
  external:'M14 4h6v6m0-6-9 9m0-8H4v15h15v-7',
  review:'M12 3 2 20h20zM12 9v4m0 3v.1'
};
function icon(name) {
  const ns='http://www.w3.org/2000/svg';
  const svg=document.createElementNS(ns,'svg'), path=document.createElementNS(ns,'path');
  for(const [k,v] of Object.entries({viewBox:'0 0 24 24',fill:'none',stroke:'currentColor','stroke-width':'1.8','stroke-linejoin':'round','stroke-linecap':'round','aria-hidden':'true'})) svg.setAttribute(k,v);
  path.setAttribute('d',paths[name]);
  svg.append(path);
  return svg;
}
document.querySelectorAll('[data-icon]').forEach(n=>n.append(icon(n.dataset.icon)));
function el(tag, text='', cls='') {
  const node=document.createElement(tag);
  node.textContent=text;
  node.className=cls;
  return node;
}
function notice(msg='') {
  $('notice').textContent=msg;
  $('notice').hidden=!msg;
  if(msg) $('notice').scrollIntoView({block:'nearest'});
}
async function api(action, data={}) {
  const r=await fetch('/'+action,{method:'POST',headers:{'Content-Type':'application/json','X-MoveSafe':token},body:JSON.stringify(data)});
  if(!r.ok) throw new Error(await r.text());
  return r.json();
}
function run(fn) {
  return async e=>{
    const button=e?.currentTarget;
    if(button)button.disabled=true;
    try{await fn()}catch(err){$('modal').close();notice(err.message)}
    finally{if(button)button.disabled=false}
  };
}
let after=false, report=null, active='All', limit=60, selected=new Set();
function reset() {
  report=null;
  selected.clear();
  $('welcome').hidden=false;
  $('save').hidden=$('report').hidden=true;
  $('filter').value='';
  $('items').replaceChildren();
  active='All';limit=60;
}
function mode(next){
  after=next;reset();notice();
  $('after').setAttribute('aria-pressed',String(after));
  $('before').setAttribute('aria-pressed',String(!after));
  $('action').textContent=after?'Scan destination':'Preview move';
  $('modeHint').textContent=after?'Review edits before writing.':'Read-only scan. Nothing will move.';
}
$('after').onclick=()=>mode(true);
$('before').onclick=()=>mode(false);
$('plan').oninput=()=>{reset();notice()};
document.querySelectorAll('[data-browse]').forEach(btn=>{
  btn.append(icon('folder'));
  btn.onclick=run(async()=>{
    const path=await api('browse');
    if(path){$(btn.dataset.browse).value=path;reset();notice()}
  });
});

async function scan(){
  reset();notice();
  const data={From:$('from').value,To:$('to').value,Extra:$('extra').value,After:after};
  const form=$('plan');
  form.inert=true;
  $('scan').disabled=true;
  $('action').textContent='Scanning…';
  try {
    report=await api('scan',data);
    render();
  } finally{
    form.inert=false;
    $('scan').disabled=false;
    $('action').textContent=after?'Scan destination':'Preview move';
  }
}
$('plan').onsubmit=e=>{e.preventDefault();scan().catch(err=>notice(err.message))};
const kinds={rewrite:'Update path',review:'Manual review',shortcut:'Shortcut',external:'External',missing:'Missing'};
function bucket(h){return h.Kind==='external'?'External':h.Kind==='rewrite'?'Path updates':'Check manually'}
function render(){
  $('welcome').hidden=true;
  $('report').hidden=$('save').hidden=false;
  const hits=report.Hits;
  $('total').textContent=hits.length;
  $('stats').replaceChildren();
  for(const [key,name] of [['file','Files scanned'],['rewrite','Path updates'],['external','External'],['review','Check manually']]){
    const cell=el('div'), label=el('span',name), pic=icon(key);
    pic.setAttribute('class',key);
    label.prepend(pic);
    cell.append(label,el('strong',(key==='file'?report.Files:hits.filter(h=>bucket(h)===name).length).toLocaleString()));
    $('stats').append(cell);
  }
  $('notes').hidden=!report.Notes.length;
  $('notes').open=false;
  $('notes').querySelector('summary').textContent='Scan notes · '+report.Skipped+' skipped';
  $('notes').querySelector('div').textContent=report.Notes.join('\n');
  $('tabs').replaceChildren();
  for(const key of ['All','Path updates','External','Check manually']){
    const b=el('button',key);
    b.onclick=()=>{active=key;limit=60;list()};
    $('tabs').append(b);
  }
  list();
}
function row(h,review=false){
  const node=el('article'), title=el('div','','rowtop');
  const root=report.After?report.To:report.From;
  const name=h.File.startsWith(root+ (root.includes('\\')?'\\':'/'))?h.File.slice(root.length+1):h.File;
  if(h.Fix&&!review){
    const cb=el('input');cb.type='checkbox';cb.checked=selected.has(h.ID);
    cb.setAttribute('aria-label','Repair '+name+' line '+h.Line);
    cb.onchange=()=>{if(cb.checked)selected.add(h.ID);else selected.delete(h.ID);updateCount()};
    title.append(cb);
  } else title.append(icon('file'));
  const filename=el('strong',review?h.File:name);filename.title=h.File;
  title.append(filename);
  if(h.Line)title.append(el('small','L'+h.Line));
  title.append(el('span',kinds[h.Kind],'tag '+h.Kind));
  const pair=el('div','','paths');
  pair.append(el('bdi',h.Path));
  if(h.Proposed)pair.append(icon('arrow'),el('bdi',h.Proposed,'new'));
  node.append(title,pair);
  if(h.Kind!=='rewrite')node.append(el('p',h.Reason,'reason'));
  return node;
}
function updateCount(){
  $('commit').hidden=!after||!report.Hits.some(h=>h.Fix);
  $('fix').disabled=!selected.size;
  $('count').textContent=selected.size+' selected';
}
function list(){
  for(const b of $('tabs').children)b.setAttribute('aria-pressed',String(b.textContent===active));
  const q=$('filter').value.toLowerCase();
  const hits=report.Hits.filter(h=>(active==='All'||bucket(h)===active)&&[h.File,h.Path,h.Proposed].some(s=>s.toLowerCase().includes(q)));
  $('items').replaceChildren(...hits.slice(0,limit).map(h=>row(h)));
  if(!hits.length)$('items').append(el('p',report.Hits.length?'No matching references.':'No matching paths in the files inspected. Check the scan scope.','empty'));
  $('more').hidden=hits.length<=limit;
  updateCount();
}
$('filter').oninput=()=>{limit=60;list()};
$('more').onclick=()=>{limit+=60;list()};
$('save').onclick=()=>{
  const a=el('a');
  a.download='movesafe-report.json';
  a.href=URL.createObjectURL(new Blob([JSON.stringify(report,null,2)],{type:'application/json'}));
  a.click();setTimeout(()=>URL.revokeObjectURL(a.href),3000);
};
function dialog(title,desc,action,fn){
  const d=$('modal');
  $('modalTitle').textContent=title;
  $('body').replaceChildren(el('p',desc));
  $('buttons').replaceChildren();
  if(action){
    const b=el('button',action,'primary');b.onclick=run(async()=>{d.close();await fn()});
    const cancel=el('button','Cancel');cancel.onclick=()=>d.close();
    $('buttons').append(cancel,b);
  }
  d.showModal();d.scrollTop=0;
}
$('close').onclick=()=>$('modal').close();
$('fix').onclick=()=>{
  const ids=[...selected], id=report.ID;
  dialog('Review repairs','Close other editors first. MoveSafe saves a local copy of each file before replacing the paths below. Check quoting and syntax.','Back up and repair',async()=>{
    const result=await api('repair',{ID:id,IDs:ids});
    const message='Files repaired: '+result.Changed+'. '+(result.Errors||[]).join('\n');
    reset();
    try{await scan();notice(message)}catch(e){notice(message+'\n'+e.message)}
  });
  ids.forEach(i=>$('body').append(row(report.Hits[i-1],true)));
};
$('history').onclick=run(async()=>{
  const data=await api('history');
  dialog('Backups',data.items.length?'Local copies are kept in '+data.dir+'. Restoring a file requires unchanged contents.':'No pending repairs. Backups will appear here after you apply edits.');
  data.items.forEach(h=>{
    const row=el('div','','backup'),label=el('div',h.File),b=el('button','Undo');
    label.append(el('small',new Date(h.Created).toLocaleString()));
    b.onclick=()=>dialog('Undo repair?',h.File,'Restore file',async()=>{
      await api('undo',{ID:h.ID});reset();notice('Restored original contents. Run a fresh scan to check paths.');
    });
    row.append(label,b);$('body').append(row);
  });
});
$('quit').onclick=()=>dialog('Stop MoveSafe?','This ends the local session. Your backups will stay on disk.','Stop',async()=>{
  await api('quit');sessionStorage.removeItem('access');
  document.body.replaceChildren(el('p','MoveSafe stopped. You can close this tab.','empty'));
});
