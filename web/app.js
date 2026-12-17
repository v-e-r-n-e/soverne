'use strict';
(()=>{
 const $=id=>document.getElementById(id);
 const all=selector=>Array.from(document.querySelectorAll(selector));
 const config=JSON.parse($('config').textContent);
 const {groups,edition,release,sha256,manifest}=config;
 const pack=window.SovereignPack;
 const offline=!!config.offline;
 const categories=[
  ['weights','Original weights','Publisher checkpoints for conversion, adaptation or preservation. Many require server hardware. Leave these out if you only want ready-to-run models.'],
  ['papers','Research papers','Search titles and abstracts with the index. The text and PDF collections add the actual papers. Individual works and versions have different terms.'],
  ['reference','Reference','Open ZIM files with Kiwix. The Library of Congress text collection uses compressed JSON Lines. Select only the languages you want.'],
  ['learning','Training & tests','For studying training stages, evaluating models and tuning adapters. These are optional for running models and reading offline.'],
  ['models','Local models','Start with a small GGUF and a compatible runtime. The larger models require substantial RAM or GPU memory. The reranker needs a separate Python environment.'],
  ['tools','Software','Keep runtimes, readers, source code and recovery tools. Install and test your own drivers and dependencies before disconnecting.'],
 ];
 const sizes=[0,1,8,24];
 const names=['','large','extra large','ultra'];
 const briefs=[
  '',
  'Large includes local models, books, maps, software and the arXiv index.',
  'Extra large adds original weights, more languages, training sets and the text of research papers.',
  'Ultra includes every collection, from small local models to original weights and research PDFs.'
 ];
 const map=new Map(groups.map(g=>[g.id,g]));
 const number=n=>n.toLocaleString('en-US');
 function bytes(n,precision=2){
  if(n>=1e12)return (n/1e12).toFixed(precision)+' TB';
  const unit=n>=1e9?['GB',1e9]:n>=1e6?['MB',1e6]:n>=1e3?['kB',1e3]:['B',1];
  const v=n/unit[1];
  return Number(v.toFixed(v>=100?0:v>=10?1:2))+' '+unit[0];
 }
 function total(gs){return gs.reduce((n,g)=>n+g.bytes,0)}
 function count(gs){return gs.reduce((n,g)=>n+g.count,0)}
 const trial=groups.filter(g=>g.trial);
 const trialSize=bytes(total(trial));
 const el=(tag,cl='',value='')=>{const node=document.createElement(tag);if(cl)node.className=cl;if(value)node.textContent=value;return node};
 const icon=id=>{const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('class','ic');svg.setAttribute('aria-hidden','true');const ref=document.createElementNS(svg.namespaceURI,'use');ref.setAttribute('href','#'+id);svg.append(ref);return svg};
 const button=(text,cl='',onclick=null)=>{const b=el('button',cl,text);b.type='button';if(onclick)b.onclick=onclick;return b};
 const external=(name,url)=>{const a=el('a','',name);a.href=url;a.target='_blank';a.rel='noopener noreferrer';a.append(icon('go'));return a};
 const selected=new Set();
 let tier=3,category='',visible=12,results=[],expanded=new Set(),shareTimeout;
 let activePlan=null,currentFiles=null,dialogGeneration=0;
 const planned=()=>groups.filter(g=>selected.has(g.id));
 const changed=()=>groups.some(g=>(g.tier<=tier)!==selected.has(g.id));
 const planText=arr=>JSON.stringify({format:1,catalog:sha256,groups:arr.map(g=>g.id)},null,2)+'\n';
 function tip(text){
  clearTimeout(shareTimeout);
  $('toast').hidden=false;$('toast').textContent=text;
  shareTimeout=setTimeout(()=>$('toast').hidden=true,4000);
 }
 function duration(){
  const rate=Number($('speed').value);
  if(!(rate>=1&&rate<=100000)){$('duration').textContent='Enter a speed';return}
  const mins=Math.ceil(total(planned())*8/(rate*1e6*60));
  const d=Math.floor(mins/1440),h=Math.floor(mins%1440/60),m=mins%60;
  $('duration').textContent=d?number(d)+'d '+h+'h':h?h+'h '+m+'m':m+' min';
 }
 function summary(){
  const gs=planned(),amount=total(gs),capacity=sizes[tier]*1e12;
  const rest=capacity-amount;
  const counts={};for(const g of gs)counts[g.section]=(counts[g.section]||0)+g.bytes;
  $('planned').textContent=bytes(amount);
  $('changed').hidden=!changed();
  $('preset-name').textContent=names[tier];
  $('preset-explain').textContent=changed()
   ?number(gs.length)+' of '+number(groups.length)+' collections selected for this drive.'
   :briefs[tier];
  all('[data-cap]').forEach(n=>n.textContent=sizes[tier]+' TB');
  $('sum').textContent=bytes(amount);
  $('sum2').textContent=rest<0?'Over by '+bytes(-rest):bytes(rest)+' free';
  $('budget-note').hidden=rest>=capacity*.03&&amount>0;
  $('budget-note').textContent=amount===0?'Choose at least one collection, or reset this drive size.':rest<0?'Over capacity by '+bytes(-rest)+'. Remove collections or choose a larger drive.':'Leave room for formatting, updates and local indexes. This selection nearly fills the drive.';
  all('[data-build]').forEach(b=>b.disabled=!amount);
  $('usage').style.width=Math.min(100,amount/capacity*100)+'%';
  $('usage').classList.toggle('over',rest<0);
  $('space-left').textContent=rest<0?bytes(-rest)+' over capacity':bytes(rest)+' free on this drive';
  all('#filters button').forEach(btn=>{
   const k=btn.dataset.key;
   const n=k?gs.filter(g=>g.section===k).length:gs.length;
   btn.setAttribute('aria-pressed',String(k===category));
   btn.lastElementChild.textContent=bytes(k?counts[k]||0:amount);
   btn.title=number(n)+(n===1?' collection selected':' collections selected');
  });
  $('filter-menu').firstElementChild.textContent=categories.find(([key])=>key===category)?.[1]||'All collections';
  duration();refreshBottom();
 }
 function applyTier(newTier,custom){
  filterMenu(false);
  tier=newTier;
  all('input[name="capacity"]').forEach(inp=>inp.checked=Number(inp.value)===tier);
  $('drive').src=(offline?'':'/')+'drive-'+sizes[tier]+'.webp';
  selected.clear();
  for(const g of groups)if(custom?custom.has(g.id):g.tier<=tier)selected.add(g.id);
  category='';$('query').value='';$('selected-only').checked=false;expanded.clear();visible=12;
  render();summary();
 }
 function filterMenu(open){
  $('filter-menu').setAttribute('aria-expanded',String(open));
 }
 function filterBy(k){
  if($('filters').contains(document.activeElement)&&$('filter-menu').offsetWidth){
   $('filter-menu').focus({preventScroll:true});
  }
  filterMenu(false);
  category=k;$('query').value='';$('selected-only').checked=false;visible=12;
  render();summary();
 }
 function initFilters(){
  const filters=$('filters');
  for(const [key,label] of [['','All collections'],...categories]){
   const btn=button('','',()=>filterBy(key));btn.dataset.key=key;
   btn.append(document.createTextNode(label),el('span'));
   filters.append(btn);
  }
 }
 const normalized=s=>s.normalize('NFKD').toLowerCase().replace(/[‐‑‒–—]/g,'-');
 const index=new Map(groups.map(g=>[g.id,normalized([g.title,g.note,g.use,g.id,g.section,...g.sources.map(s=>s.name),g.keywords||''].join(' '))]));
 function render(){
  const terms=normalized($('query').value.trim()).split(/\s+/).filter(Boolean);
  results=groups.filter(g=>(!category||g.section===category)&&(!$('selected-only').checked||selected.has(g.id))&&terms.every(w=>index.get(g.id).includes(w)));
  const note=categories.find(k=>k[0]===category)?.[2]||'';
  $('scope-note').hidden=!note;$('scope-note').textContent=note;
  $('groups').replaceChildren(...results.slice(0,visible).map(makeRow));
  document.querySelector('.no-results').hidden=!!results.length;
  $('more').hidden=results.length<=visible;
  $('more').textContent='Show '+Math.min(12,Math.max(0,results.length-visible))+' more collections';
  updateToggle();
 }
 function updateToggle(){
  const active=results.filter(g=>selected.has(g.id)).length;
  $('count').textContent=active+' of '+results.length+' selected';
  $('toggle-visible').textContent=active===results.length?'Clear all '+results.length:'Select all '+results.length;
  $('toggle-visible').hidden=!results.length;
 }
 function makeRow(g){
  const row=el('article','row');
  const select=el('label','check'),box=el('input');box.type='checkbox';box.checked=selected.has(g.id);box.setAttribute('aria-label',g.title);
  select.append(box,icon('check'));
  const show=button('','expand');
  const main=el('span');main.append(el('strong','',g.title),el('span','desc',g.note));
  show.append(main,el('span','size',bytes(g.bytes)),icon('chev'));
  show.setAttribute('aria-controls','detail-'+g.id);
  const head=el('div','row-top');head.append(select,show);
  const panel=el('div','expanded');panel.id='detail-'+g.id;
  row.append(head,panel);
  function open(on){
   row.classList.toggle('open',on);panel.hidden=!on;
   show.setAttribute('aria-expanded',String(on));
   if(on&&!panel.children.length){
    panel.append(el('p','',g.use));
    for(const s of g.sources){
     const line=el('div','source-line');line.append(external(s.name,s.url),el('span','',s.rights));
     panel.append(line);
    }
    const controls=el('div','actions');
    controls.append(button('View '+number(g.count)+(g.count===1?' file':' files'),'outline',()=>browseFiles(g)),el('code','',g.id));
    panel.append(controls);
   }
  }
  show.onclick=()=>{if(expanded.has(g.id))expanded.delete(g.id);else expanded.add(g.id);open(expanded.has(g.id))};
  box.onchange=()=>{
   if(box.checked)selected.add(g.id);else selected.delete(g.id);
   if($('selected-only').checked)render();else updateToggle();
   summary();
  };
  open(expanded.has(g.id));
  return row;
 }
 function refreshBottom(){
  const here=$('collections').getBoundingClientRect();
  $('bottom').hidden=document.querySelector('.cta').getBoundingClientRect().bottom>0||here.bottom<90||!!document.querySelector('dialog[open]');
 }
 async function share(){
  const u=new URL(offline?'https://sovereign.verne.sh/':location.origin+'/');
  const part=new URLSearchParams({size:names[tier].replace(' ','-')});
  if(changed()){
   const out=groups.filter(g=>!selected.has(g.id));
   const inc=planned();
   if(out.length<inc.length)part.set('omit',out.map(g=>g.id).join(','));
   else part.set('pick',inc.map(g=>g.id).join(','));
   part.set('edition',edition);
  }
  u.hash=part.toString().replaceAll('%2C',',');
  try{await navigator.clipboard.writeText(u.href);tip('Plan link copied')}catch{window.prompt('Copy your plan link',u.href)}
 }
 function loadHash(){
  const q=new URLSearchParams(location.hash.slice(1));
  const size=q.get('size')||new URLSearchParams(location.search).get('size')||'';
  const t=names.indexOf(size.replace('-',' '));
  let wanted;
  if(q.has('pick')||q.has('omit')){
   const set=new Set((q.get('pick')??q.get('omit')).split(',').filter(Boolean));
   if(q.get('edition')!==edition||Array.from(set).some(x=>!map.has(x))){
    tip('This shared plan uses a different catalog. Showing the standard preset.')
   }else wanted=q.has('pick')?set:new Set(groups.filter(g=>!set.has(g.id)).map(g=>g.id));
  }
  applyTier(t>0?t:3,wanted);
 }
 let full=null;
 async function details(){
  if(!full&&offline){
    const data=JSON.parse($('offline-data').textContent);
    full=Promise.resolve(new Map(data.groups.map(g=>[g.id,g])));
   }
   if(!full)full=pack.fetchChecked(manifest,sha256).then(bytes=>{
   const data=JSON.parse(new TextDecoder().decode(bytes));return new Map(data.groups.map(g=>[g.id,g]));
  }).catch(e=>{full=null;throw e});
  return full;
 }
 async function browseFiles(g){
  const dialog=$('files');
  currentFiles=g.id;$('file-title').textContent=g.title;$('file-search').value='';
  $('file-rows').replaceChildren();$('next-files').hidden=true;
  $('file-count').textContent='Checking catalog…';
  dialog.showModal();dialog.scrollTop=0;refreshBottom();
  try{
   const data=await details();
   if(currentFiles!==g.id)return;
   const files=data.get(g.id).files;
   let limit=40;
   function renderFiles(){
    const q=normalized($('file-search').value);
    const found=files.filter(f=>normalized(f.path+' '+(f.name||'')).includes(q));
    $('file-count').textContent=number(found.length)+' of '+number(files.length)+' files · '+bytes(found.reduce((n,f)=>n+f.size,0));
    $('file-rows').replaceChildren();
    for(const f of found.slice(0,limit)){
     const item=el('div','file-row'),top=el('div','file-top');
     top.append(el('strong','',f.path),el('span','',bytes(f.size)));
     const hash=el('div','file-hash');hash.append(el('code','',f.sha256));
     const actions=el('div','file-actions');
     const copy=button('Copy SHA-256','',async()=>{
      try{await navigator.clipboard.writeText(f.sha256);copy.textContent='Copied'}catch{copy.textContent='Select the hash above'}
     });
     actions.append(external('Download '+bytes(f.size),f.url),copy);
     if(!offline){
      // Pass the public catalog path only. A local drive and plan stay private.
      const params=new URLSearchParams({
       template:'broken-file.yml',
       version:release.version+' ('+edition+')',
       collection:f.path
      });
      const report=external('Report a problem','https://github.com/v-e-r-n-e/sovereign/issues/new?'+params);
      report.className='report';
      actions.append(report);
     }
     item.append(top,hash,actions);$('file-rows').append(item);
    }
    $('next-files').hidden=found.length<=limit;
   }
   $('file-search').oninput=()=>{limit=40;renderFiles()};
   $('next-files').onclick=()=>{limit+=40;renderFiles()};
   renderFiles();
  }catch(err){$('file-count').textContent=err.message}
 }

function initPlatform(){
  const ua=navigator.userAgent;
  const mobile=/Android|iPhone|iPad/i.test(ua)||(navigator.platform==='MacIntel'&&navigator.maxTouchPoints>1);
  let suggested=mobile?'':/Windows/.test(ua)?'windows-amd64':/Macintosh/.test(ua)?'darwin-arm64':/Linux/.test(ua)?(/aarch64|arm64/i.test(ua)?'linux-arm64':'linux-amd64'):'';
  $('os').add(new Option('Choose a computer…',''));
  for(const b of release.binaries)$('os').add(new Option(b.label,b.id));
  $('os').value=suggested;
 }
 const buildInfo=()=>release.binaries.find(b=>b.id===$('os').value);
 function updateOS(){
  const b=buildInfo();
  $('post').hidden=true;$('action-result').textContent='';
  $('download').disabled=!b;
  $('download').querySelector('span').textContent=b?'Download ZIP · '+bytes(b.size):'Download ZIP';
  $('release-hash').textContent=b?'SHA-256 of the program inside the ZIP\n'+b.digest:'';
  $('os-tip').textContent=!b?'Use a desktop or laptop to run the builder. You can save a plan on mobile.':b.id==='darwin-amd64'?'For Intel Macs. The included llama.cpp Mac runtime is Apple silicon only. Test an Intel-compatible runtime separately.':b.id==='darwin-arm64'?'For Macs with an Apple chip. Check About This Mac. The program is unsigned and macOS may block it.':b.id.startsWith('windows')?'For Windows. Check System type in Settings → System → About. Windows may flag unsigned programs.':'For a 64-bit Linux system. Check your architecture with uname -m.';
  $('launch').textContent=b?.id.startsWith('windows')?'Open PowerShell in that folder and run the program.':'Open a terminal in that folder and run the program.';
  $('launch').append(el('pre','',b?.id.startsWith('windows')?'.\\sovereign.exe':'./sovereign'));
  if(offline){
   $('download').disabled=false;
   $('download').querySelector('span').textContent='Save plan JSON';
   $('os-tip').textContent='Find your platform ZIP in the release folder of this recovery pack.';
   if(b){
    const link=el('a','','Open '+b.label+' ZIP');
    link.href='release/'+b.url.split('/').pop();link.download='';
    $('os-tip').append(' ',link);
   }
  }
 }
 function showBundle(isTrial){
  dialogGeneration++;
  const gs=isTrial?trial:planned();
  if(!gs.length)return;
  const id=isTrial?'trial':changed()?'custom':names[tier].replace(' ','-');
  activePlan={groups:gs,id};
  $('bundle-mode').textContent=isTrial?'Small trial':sizes[tier]+' TB drive'+(changed()?' (custom)':'');
  $('bundle-title').textContent=isTrial?'Try the library':'Get the builder';
  const over=total(gs)>sizes[tier]*1e12;
  $('bundle-info').textContent=isTrial?'Test a small Qwen model, a Kiwix manual and paper search. The ZIP contains the builder and plan. Confirm the separate trial transfer on your computer.':over?'This selection exceeds the drive size. Reduce it or use a larger drive. The ZIP contains only the builder and your plan.':'The ZIP contains the program and your plan. The builder downloads the files directly from their source hosts after you check the destination and confirm.';
  if(offline){
   $('bundle-title').textContent='Save this plan';
   $('bundle-info').textContent='Extract the matching program ZIP from the release folder. Put sovereign-plan.json next to the program. New library files still require access to their publishers.';
  }
  $('bundle-total').textContent=bytes(total(gs));
  $('bundle-count').textContent=number(gs.length);$('bundle-files').textContent=number(count(gs));
  updateOS();
  $('bundle').showModal();$('bundle').scrollTop=0;refreshBottom();
 }
 async function downloadZip(){
  const plan=activePlan,b=buildInfo();
  if(offline&&plan){
   pack.save('sovereign-plan.json',planText(plan.groups),'application/json');
   $('action-result').textContent='Save the plan next to the extracted program.';return;
  }
  if(!b||!plan)return;
  const token=++dialogGeneration;
  $('download').disabled=true;$('os').disabled=true;
  $('action-result').textContent='Downloading and checking the builder…';
  try{
   const base=await pack.fetchChecked(b.url,b.sha256);
   if(token!==dialogGeneration)return;
   const result=pack.build(base,planText(plan.groups));
   pack.save('sovereign-'+plan.id+'-'+b.id+'.zip',result);
   $('action-result').textContent='Builder checksum verified. Check your downloads for the ZIP.';
   $('post').hidden=false;
   $('download').querySelector('span').textContent='Download again';
   $('post').scrollIntoView({block:'nearest'});
  }catch(err){$('action-result').textContent=err.message}
  finally{if(token===dialogGeneration){$('download').disabled=false;$('os').disabled=false}}
 }
 async function exportPlan(type){
  const plan=activePlan;if(!plan)return;
  if(type==='plan'){
   pack.save('sovereign-plan.json',planText(plan.groups),'application/json');
   return;
  }
  $('action-result').textContent='Checking the file list…';
  try{
   const data=await details();
   if(plan!==activePlan)return;
   const csv=type==='csv',out=csv?['path,bytes,sha256,url,source,revision,rights\r\n']:[];
   const quote=v=>'"'+String(v).replaceAll('"','""')+'"';
   for(const group of plan.groups){
    const g=data.get(group.id);
    for(const f of g.files){
     const src=g.sources[f.source];
     out.push(csv?[f.path,f.size,f.sha256,f.url,src.url,src.version,src.rights].map(quote).join(',')+'\r\n':f.sha256+'  '+f.path+'\n');
    }
   }
   pack.save('sovereign-'+plan.id+(csv?'.csv':'.sha256'),out.join(''),csv?'text/csv;charset=utf-8':'text/plain');
   $('action-result').textContent='File list ready. Check your downloads.';
  }catch(e){$('action-result').textContent=e.message}
 }

 all('[data-trial]').forEach(node=>node.textContent=trialSize);
 all('input[name=capacity]').forEach(i=>i.onchange=()=>applyTier(Number(i.value)));
 $('filter-menu').onclick=()=>filterMenu($('filter-menu').getAttribute('aria-expanded')!=='true');
 $('filters').addEventListener('keydown',event=>{
  if(event.key==='Escape'&&$('filter-menu').offsetWidth){
   filterMenu(false);
   $('filter-menu').focus();
  }
 });
 $('reset').onclick=()=>applyTier(tier);
 $('query').oninput=()=>{visible=12;render()};
 $('more').onclick=()=>{visible+=12;render()};
 $('selected-only').onchange=()=>{visible=12;render()};
 $('clear-search').onclick=()=>filterBy('');
 $('toggle-visible').onclick=()=>{
  const clear=results.every(g=>selected.has(g.id));
  results.forEach(g=>clear?selected.delete(g.id):selected.add(g.id));
  render();summary();
 };
 $('speed').oninput=duration;
 $('share').onclick=share;
 all('[data-build]').forEach(b=>b.onclick=()=>showBundle(false));
 $('trial').onclick=()=>showBundle(true);
 $('os').onchange=updateOS;
 $('download').onclick=downloadZip;
 all('[data-export]').forEach(b=>b.onclick=()=>exportPlan(b.dataset.export));
 all('[data-close]').forEach(b=>b.onclick=()=>$(b.dataset.close).close());
 for(const d of all('dialog')){
  d.addEventListener('click',ev=>{if(ev.target===d){const b=d.getBoundingClientRect();if(ev.clientY<b.top||ev.clientX<b.left||ev.clientY>b.bottom||ev.clientX>b.right)d.close()}});
  d.addEventListener('close',()=>{
   dialogGeneration++;activePlan=null;currentFiles=null;$('os').disabled=false;refreshBottom();
  });
 }
 window.addEventListener('scroll',refreshBottom,{passive:true});
 window.addEventListener('resize',refreshBottom);
 window.addEventListener('hashchange',()=>{if(location.hash.startsWith('#size='))loadHash()});
 if(offline){
  all('[data-build]').forEach(button=>button.lastChild.textContent='Save plan');
 }
 initPlatform();initFilters();loadHash();
 if(location.hash==='#trial')showBundle(true);
 if(location.hash==='#builder')showBundle(false);
})();

