'use strict';
(()=>{
 const $=id=>document.getElementById(id);
 const all=selector=>Array.from(document.querySelectorAll(selector));
 const config=JSON.parse($('config').textContent);
 const {groups,edition,release,sha256,manifest}=config;
 const pack=window.SovernePack;
 const offline=!!config.offline;
 let onPhone=false,restored=false;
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
 const platforms={linux:'Linux',macos:'macOS',windows:'Windows',android:'Android'};
 const targets=Object.keys(platforms);
 let systems=targets.slice(),trial=[], index=new Map(),currentOS='';
 const normalized=s=>s.normalize('NFKD').toLowerCase().replace(/[‐‑‒–—]/g,'-');
 const matchesOS=(f,wanted=systems)=>f.tags.includes('os:all')||wanted.some(os=>f.tags.includes('os:'+os));
 const lockNames=(f,wanted=systems)=>(f.locks||[]).filter(name=>wanted.includes(name.split('-')[1]));
 const annotated=g=>(g.serving||[]).filter(m=>g.shown.has(m.source));
 function targetSystems(wanted){
  systems=targets.filter(os=>wanted.includes(os));
  all('input[name=target]').forEach(i=>i.checked=systems.includes(i.value));
  for(const g of groups){
   const active=g.variants.filter(v=>!v.systems.length||v.systems.some(os=>systems.includes(os)));
   g.bytes=total(active);g.count=count(active);
   g.tags=[...new Set(active.flatMap(v=>v.tags))].filter(t=>!t.startsWith('os:')||t==='os:all'||systems.includes(t.slice(3))).sort();
   g.shown=new Set(active.flatMap(v=>v.sources));
   g.routes={};
   for(const v of active)for(const [i,record] of Object.entries(v.routes)){
    const acc=g.routes[i]||(g.routes[i]={});
    for(const [key,n] of Object.entries(record))acc[key]=(acc[key]||0)+n;
   }
   index.set(g.id,normalized([g.title,g.note,g.use,g.id,g.section,...g.sources.filter((s,i)=>g.shown.has(i)).map(s=>s.name),g.keywords||'',...g.tags,...annotated(g).flatMap(m=>[m.engine,m.hardware,m.status,...m.profiles.map(profileLabel)])].join(' ')));
  }
  trial=groups.filter(g=>g.trial&&g.count);
  all('[data-trial]').forEach(node=>node.textContent=bytes(total(trial)));
  $('target-info').textContent=systems.length===1&&systems[0]==='android'?
    'Use a computer to download. For mobile reading and chat, keep Kiwix for Android and a GGUF app. The trial alone contains data only.':
    'Shared files count once. OS choices change which software gets saved.';
  const shortcut=$('target-shortcut');
  const allSystems=systems.length===targets.length;
  shortcut.hidden=!currentOS&&allSystems;
  shortcut.textContent=allSystems?'Only '+(platforms[currentOS]||'this system'):'All systems';
  shortcut.onclick=()=>{targetSystems(allSystems?[currentOS]:targets);visible=12;render();summary()};
 }
 // Keep the card count, OS and memory on the same documented configuration.
 // Two smaller cards cannot substitute for a larger one in a single-card setup.
 const chipSets={cuda:['cuda','gb10','rtxpro','h100','h200','b200','b300'],
  blackwell:['gb10','rtxpro','b200','b300'],rocm:['strix','rocm']};
 const graphics=new Set(['cuda','blackwell','rtxpro','h100','h200','b200','b300']);
 const hwLabels={cpu:'CPU',cuda:'NVIDIA CUDA',gb10:'DGX Spark',rtxpro:'RTX PRO 6000 Blackwell',
  metal:'Apple silicon',strix:'Strix Halo',h100:'H100',h200:'H200',b200:'B200',b300:'B300'};
 const filterFields=['hardware','route','memory','cards','host-memory'];
 for(const id of ['memory','host-memory']){
  const field=$(id);
  field.add(new Option('Any',''));
  for(const gb of [4,6,8,12,16,24,32,48,64,80,96,128,141,160,180,192,256,288,384,512,768,1024]){
   field.add(new Option(number(gb)+' GB',String(gb)));
  }
 }
 function resetFilterFields(){
  for(const id of filterFields)$(id).value='';
 }
 function reading(){
  const chip=$('hardware').value;
  return {chip,mem:Number($('memory').value),cards:Number($('cards').value),host:Number($('host-memory').value),route:$('route').value};
 }
 function filtersChanged(field){
  if(field==='hardware')for(const id of ['memory','cards','host-memory'])$(id).value='';
  visible=12;render();
 }
 function matchProfile(p,filter){
  const {chip,mem,cards,host}=filter;
  if(!chip)return true;
  const same=(chipSets[chip]||[chip]).includes(p.device);
  const appleCPU=chip==='metal'&&p.device==='cpu'&&p.systems.includes('macos')&&systems.includes('macos');
  if(!(same||appleCPU)||!p.systems.some(os=>systems.includes(os)))return false;
  const shared=['gb10','metal','strix'].includes(p.device);
  // A per-card limit applies to discrete cards only. Spark is unified.
  if(mem&&(shared&&graphics.has(chip)||p.memory>mem))return false;
  if(!shared&&cards&&p.count>cards)return false;
  if(host&&p.host&&p.host>host)return false;
  return true;
 }
 const providers={openface:'OpenFace',pirateface:'Pirate Face',duke:'Duke’s Archives'};
 const anyTorrent=(s,r)=>(s.torrents||[]).some(t=>r==='torrent'||t.provider===r);
 function sourceFits(s,stats,r){
  if(!r)return true;
  if(r==='full')return stats.mirrors===stats.count;
  if(r==='mirror')return stats.mirrors>0;
  if(r==='modelscope')return stats.mirrors>0&&s.url.startsWith('https://huggingface.co/');
  if(r==='ipfs')return stats.ipfs>0;
  return anyTorrent(s,r);
 }
 function matchingProfiles(g,m,f){
  return sourceFits(g.sources[m.source],g.routes[m.source],f.route)?m.profiles.filter(p=>matchProfile(p,f)):[];
 }
 function fits(g,f){
  const rows=annotated(g);
  if(rows.length)return rows.some(m=>matchingProfiles(g,m,f).length);
  if(f.chip&&(g.section!=='tools'||!g.tags.includes('hardware:'+f.chip)||f.mem||f.cards||f.host))return false;
  return !f.route||[...g.shown].some(i=>sourceFits(g.sources[i],g.routes[i],f.route));
 }
 function profileLabel(p){
  const device=hwLabels[p.device]||p.device;
  const shared=['gb10','metal','strix'].includes(p.device);
  const unit=p.device==='cpu'?' RAM':shared?' unified':'';
  return (p.count>1?p.count+' × ':'')+device+' · '+p.memory+' GB'+unit+(p.host?' · '+p.host+' GB host RAM':'');
 }
 function updateFilters(f){
  const cards=graphics.has(f.chip);
  const models=!['reference','papers','learning'].includes(category);
  $('chip-field').hidden=!models;
  $('memory-field').hidden=!models||!f.chip||f.chip==='vulkan';
  $('memory-label').textContent=cards?'Memory per card':f.chip==='cpu'?'RAM':'Unified memory';
  $('cards-field').hidden=$('host-field').hidden=!models||!cards;
  $('filter-hint').textContent=!f.chip&&!f.route?'Filters leave your selection unchanged.':
   f.chip==='vulkan'?'Vulkan tools only. No model recipes specify Vulkan. Your selection stays the same.':
   (f.chip?'Estimates for one setup on a selected OS. '+(cards?'Memory is per card. Host RAM limits apply where specified. ':''):'')+
   (f.route?'A source may cover part of a collection. ':'')+'Filters leave your selection unchanged.';
 }
 const needs=(m,os)=>[...new Set([...m.needs,...os.flatMap(k=>m.bySystem?.[k]||[])])];
 function compatibility(gs){
  const ids=new Set(gs.map(g=>g.id)),missing=new Set();
  let incomplete=0,otherOS=0,extra=0;
  for(const g of gs)for(const m of annotated(g)){
   const compatible=systems.filter(os=>m.systems.includes(os)&&needs(m,[os]).every(id=>map.get(id).variants.some(v=>!v.systems.length||v.systems.includes(os))));
   if(!compatible.length){otherOS++;continue}
   const gap=needs(m,compatible).filter(id=>!ids.has(id));
   if(gap.length){
    incomplete++;
    for(const id of gap)missing.add(id);
   }
   if(m.status==='external')extra++;
  }
  const warnings=[];
  if(incomplete)warnings.push(incomplete+(incomplete===1?' model needs':' models need')+' companion tools');
  if(extra)warnings.push(extra+(extra===1?' model needs':' models need')+' a separate container');
  if(otherOS)warnings.push(otherOS+(otherOS===1?' model uses':' models use')+' another system');
  return {incomplete,missing,warnings,otherOS,extra};
 }
 function updateCompatibility(gs){
  const audit=compatibility(gs);
  const tools=[...audit.missing].map(id=>map.get(id));
  $('compatibility').hidden=!tools.length;
  $('compat-summary').textContent=tools.length?'Missing software for '+audit.incomplete+(audit.incomplete===1?' model':' models'):'';
  $('add-tools').hidden=!tools.length;
  $('add-tools').textContent='Add tools · '+bytes(total(tools));
  $('add-tools').onclick=()=>{
   for(const tool of tools)selected.add(tool.id);
   render();summary();
   $('query').focus({preventScroll:true});tip('Companion tools added');
  };
 }
 function copyButton(label,value){
  return button(label,'text copy-value',async()=>{
   try{await navigator.clipboard.writeText(value);tip('Copied to clipboard')}
   catch{window.prompt('Copy this value',value)}
  });
 }
 function addServing(panel,m,g){
  const row=el('div','serving-note');
  const f=reading(),profiles=matchingProfiles(g,m,f);
  const target=(offline?'setups.html':'/setups/')+'#'+g.id+'-'+m.source;
  const link=el('a','setup-link','View setup');
  link.href=target;link.setAttribute('aria-label','View setup for '+g.sources[m.source].name);
  link.append(icon('arrow'));
  const prefix=(f.chip||f.route)&&!profiles.length?'Also included · ':'';
  const profile=profiles[0]||m.profiles[0];
  row.append(el('span','',prefix+profileLabel(profile)+(m.profiles.length>1?' and other options':'')),link);
  panel.append(row);
 }
 function magnet(t){
  return 'magnet:?xt=urn:btih:'+t.v1+(t.v2?'&xt=urn:btmh:1220'+t.v2:'')+'&dn='+encodeURIComponent(t.name);
 }
 const peerNote='A torrent client can expose your IP address and upload to peers. Check the license and file selection before starting.';
 function addRoutes(panel,g,i,s){
  const info=g.routes[i],torrents=s.torrents||[];
  if(!info.mirrors&&!info.ipfs&&!torrents.length)return;
  const area=el('details','source-routes');
  const provider=s.url.startsWith('https://huggingface.co/')?'ModelScope':'HTTPS mirror';
  const labels=[];
  if(info.mirrors)labels.push(provider+' '+number(info.mirrors)+'/'+number(info.count));
  if(torrents.length)labels.push(torrents.length===1?'1 torrent':torrents.length+' torrents');
  if(info.ipfs)labels.push('IPFS '+number(info.ipfs)+'/'+number(info.count));
  area.append(el('summary','',labels.join(' · ')));
  if(info.mirrors){
   const gap=info.count-info.mirrors;
   const status=gap?number(gap)+(gap===1?' file needs':' files need')+' another source ('+bytes(info.bytes-info.mirrorBytes)+').':'Every file has a matching mirror.';
   area.append(el('p','',provider+' covers '+bytes(info.mirrorBytes)+' of '+bytes(info.bytes)+'. '+status+' The downloader checks SHA-256 whichever source it uses.'));
   area.append(el('p','',provider==='ModelScope'?'Run plan --no-hf to find gaps or fetch --prefer-mirrors to try mirrors first.':'Use fetch --prefer-mirrors to try alternate HTTPS links first.'));
  }
  if(info.ipfs)area.append(el('p','',number(info.ipfs)+(info.ipfs===1?' file has an IPFS identifier.':' files have IPFS identifiers.')+' Use the file list to copy a CID. Public gateways and peers can see requests.'));
  if(info.mirrors||info.ipfs)area.append(button('View file sources','text',()=>browseFiles(g)));
  if(torrents.length){
   area.append(el('p','peer-note',peerNote));
   for(const t of torrents){
    const route=el('div','torrent');
    const extras=t.files-info.count;
    route.append(el('strong','',providers[t.provider]+' · '+bytes(t.bytes)+' total'),
     el('p','',number(info.count)+' of '+number(t.files)+' files in the plan · '+bytes(info.bytes)+(extras?'. Skip '+number(extras)+(extras===1?' extra file.':' extra files.'):' selected.')),
     el('code','',t.v1),copyButton('Copy magnet',magnet(t)));
    if(t.url)route.append(external('OpenFace .torrent',t.url));
    area.append(route);
   }
   area.append(el('p','', 'Use your own client, then run soverne import --from DIR on the completed folder. Soverne never starts a torrent or seeds files.'));
  }
  const chosen=$('route').value;
  area.open=!!chosen&&sourceFits(s,info,chosen);
  panel.append(area);
 }
 function planSourceInfo(gs){
  const links=new Map();
  let gap=0,bytesMissing=0;
  for(const g of gs){
   for(const i of g.shown){
    const s=g.sources[i],r=g.routes[i];
    for(const t of s.torrents||[])links.set(t.v1,magnet(t));
    if(s.url.startsWith('https://huggingface.co/')){
     gap+=r.count-r.mirrors;bytesMissing+=r.bytes-r.mirrorBytes;
    }
   }
  }
  return {links:[...links.values()],gap,bytesMissing};
 }
 const el=(tag,cl='',value='')=>{const node=document.createElement(tag);if(cl)node.className=cl;if(value)node.textContent=value;return node};
 const icon=id=>{const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('class','ic');svg.setAttribute('aria-hidden','true');const ref=document.createElementNS(svg.namespaceURI,'use');ref.setAttribute('href','#'+id);svg.append(ref);return svg};
 const button=(text,cl='',onclick=null)=>{const b=el('button',cl,text);b.type='button';if(onclick)b.onclick=onclick;return b};
 const external=(name,url)=>{const a=el('a','',name);a.href=url;a.target='_blank';a.rel='noopener noreferrer';a.append(icon('go'));return a};
 const selected=new Set();
 let tier=3,category='',visible=12,results=[],expanded=new Set(),shareTimeout;
 let activePlan=null,currentFiles=null,dialogGeneration=0;
 const planned=()=>groups.filter(g=>g.count&&selected.has(g.id));
 const customGroups=()=>groups.some(g=>(g.tier<=tier)!==selected.has(g.id));
 const changed=()=>systems.length!==targets.length||customGroups();
 const planText=(arr,wanted)=>JSON.stringify({format:1,catalog:sha256,groups:arr.map(g=>g.id),...(wanted.length===targets.length?{}:{systems:wanted})},null,2)+'\n';
 function tip(text){
  restored=false;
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
  hideLink();
  if(restored){restored=false;clearTimeout(shareTimeout);$('toast').hidden=true}
  const gs=planned(),amount=total(gs),capacity=sizes[tier]*1e12;
  const rest=capacity-amount;
  const counts={};for(const g of gs)counts[g.section]=(counts[g.section]||0)+g.bytes;
  $('planned').textContent=bytes(amount);
  $('send-plan').disabled=$('share').disabled=!amount;
  $('changed').hidden=!changed();
  $('preset-explain').textContent=changed()
   ?number(gs.length)+' of '+number(groups.filter(g=>g.count).length)+' collections selected for this drive.'
   :briefs[tier];
  all('[data-cap]').forEach(n=>n.textContent=sizes[tier]+' TB');
  $('sum').textContent=bytes(amount);
  $('sum2').textContent=rest<0?'Over by '+bytes(-rest):bytes(rest)+' left in plan';
  $('budget-note').hidden=rest>=capacity*.02&&amount>0;
  $('budget-note').textContent=amount===0?'Choose at least one collection, or reset this drive size.':rest<0?'Over capacity by '+bytes(-rest)+'. Remove collections or choose a larger drive.':'Leave room for formatting, updates and local indexes. This selection nearly fills the drive.';
  all('[data-build]').forEach(b=>b.disabled=!amount);
  $('space-left').textContent=rest<0?bytes(-rest)+' over capacity':bytes(rest)+' left in this plan';
  all('#filters button').forEach(btn=>{
   const k=btn.dataset.key;
   const n=k?gs.filter(g=>g.section===k).length:gs.length;
   btn.setAttribute('aria-pressed',String(k===category));
   btn.lastElementChild.textContent=bytes(k?counts[k]||0:amount);
   btn.title=number(n)+(n===1?' collection selected':' collections selected');
  });
  $('filter-menu').firstElementChild.textContent=categories.find(([key])=>key===category)?.[1]||'All collections';
  updateCompatibility(gs);duration();refreshBottom();
 }
 function applyTier(newTier,custom){
  filterMenu(false);
  tier=newTier;
  all('input[name="capacity"]').forEach(inp=>inp.checked=Number(inp.value)===tier);
  $('drive').src=(offline?'':'/')+'drive-'+sizes[tier]+'.webp';
  selected.clear();
  for(const g of groups)if(custom?custom.has(g.id):g.tier<=tier)selected.add(g.id);
  category='';resetFilterFields();$('query').value='';$('selected-only').checked=false;expanded.clear();visible=12;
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
  category=k;resetFilterFields();$('query').value='';$('selected-only').checked=false;visible=12;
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
 function render(){
  const filter=reading();updateFilters(filter);
  const terms=normalized($('query').value.trim()).split(/\s+/).filter(Boolean);
  results=groups.filter(g=>g.count&&fits(g,filter)&&(!category||g.section===category)&&(!$('selected-only').checked||selected.has(g.id))&&terms.every(w=>index.get(g.id).includes(w)));
  const note=categories.find(k=>k[0]===category)?.[2]||'';
  $('scope-note').hidden=!note;$('scope-note').textContent=note;
  $('groups').replaceChildren(...results.slice(0,visible).map(makeRow));
  document.querySelector('.no-results').hidden=!!results.length;
  $('more').hidden=results.length<=visible;
  const remaining=Math.min(12,Math.max(0,results.length-visible));
  $('more').textContent='Show '+remaining+(remaining===1?' more collection':' more collections');
  updateToggle();
 }
 function updateToggle(){
  const active=results.filter(g=>selected.has(g.id)).length;
  $('count').textContent=active+' of '+results.length+' selected';
  $('toggle-visible').textContent=results.length===1?(active?'Deselect':'Select'):(active===results.length?'Clear all '+results.length:'Select all '+results.length);
  $('toggle-visible').hidden=!results.length;
 }
 function makeRow(g){
  const row=el('article','row');
  const select=el('label','check'),box=el('input');box.type='checkbox';box.checked=selected.has(g.id);box.setAttribute('aria-label',g.title);
  select.append(box,icon('check'));
  const show=button('','expand');
  const main=el('span');main.append(el('strong','',g.title),el('span','desc',g.note));
  const f=reading(),entries=annotated(g);
  if(entries.length&&(f.chip||f.route)){
   const matches=entries.filter(m=>matchingProfiles(g,m,f).length);
   const profile=matchingProfiles(g,matches[0],f)[0];
   const text=entries.length>1?matches.length+' of '+entries.length+' models match · saves the whole collection':f.chip?profileLabel(profile):'';
   if(text)main.append(el('span','fit-info',text));
  }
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
    for(const [i,s] of g.sources.entries()){
     if(!g.shown.has(i))continue;
     const line=el('div','source-line');line.append(external(s.name,s.url),el('span','',bytes(g.routes[i].bytes)+' · '+s.rights));
     panel.append(line);addRoutes(panel,g,i,s);
     for(const m of annotated(g))if(m.source===i)addServing(panel,m,g);
    }
    const tags=el('details','group-tags');
    tags.append(el('summary','',g.tags.length+' tags'),el('p','asset-tags',g.tags.join(' · ')));
    panel.append(tags);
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
  const main=document.querySelector('.cta').getBoundingClientRect();
  $('bottom').hidden=main.bottom>=main.height/2||here.bottom<90||!!document.querySelector('dialog[open]');
 }
 const linkBox=$('share-result'),linkField=$('plan-link');
 let linkTrigger,linkGeneration=0;
 function hideLink(){
  linkGeneration++;
  linkBox.hidden=true;
  linkField.value='';
  $('share-status').replaceChildren();
  $('share-via').onclick=null;
 }
 $('hide-link').onclick=()=>{hideLink();linkTrigger?.focus({preventScroll:true})};
 linkField.onclick=()=>linkField.select();
 function planLink(isTrial){
  const u=new URL(offline||location.hostname==='sovereign.verne.sh'?'https://so.verne.sh/':location.origin+'/');
  const part=new URLSearchParams({size:names[tier].replace(' ','-')});
  if(isTrial){
   if(systems.length===targets.length)u.hash='trial';
   else{
    part.set('size','large');part.set('pick',trial.map(g=>g.id).join(','));
    part.set('systems',systems.join(','));part.set('edition',edition);
   }
  }else if(changed()){
   if(customGroups()){
    const out=groups.filter(g=>!selected.has(g.id));
    const inc=groups.filter(g=>selected.has(g.id));
    if(out.length<inc.length)part.set('omit',out.map(g=>g.id).join(','));
    else part.set('pick',inc.map(g=>g.id).join(','));
   }
   part.set('edition',edition);
   if(systems.length!==targets.length)part.set('systems',systems.join(','));
  }
  if(!u.hash)u.hash=part.toString().replaceAll('%2C',',');
  return u.href;
 }
 async function share(native=false,isTrial=false){
  hideLink();
  const token=linkGeneration,review=$('bundle').open;
  const data={title:isTrial?'Soverne trial':'Soverne · '+sizes[tier]+' TB plan',url:planLink(isTrial)};
  linkTrigger=document.activeElement;
  if(native&&navigator.share){
   try{await navigator.share(data);return}
   catch(err){if(err.name==='AbortError'||token!==linkGeneration)return}
  }
  let copied=false;
  try{await navigator.clipboard.writeText(data.url);copied=true}catch{}
  if(token!==linkGeneration)return;
  if(copied&&!review){tip(native?'Link copied. Open it on your computer.':'Plan link copied');return}
  // A modal makes everything outside it inert, including the page toast.
  if(review)document.querySelector('.review-actions').after(linkBox);
  else document.body.append(linkBox);
  linkField.value=data.url;
  linkBox.hidden=false;
  $('share-via').hidden=native||!navigator.share;
  $('share-via').onclick=async()=>{
   try{await navigator.share(data)}
   catch(err){if(err.name!=='AbortError'&&token===linkGeneration)selectLink()}
  };
  function selectLink(){
   $('share-status').textContent='Copy this link to share your plan.';
   linkField.focus();linkField.select();linkField.scrollLeft=0;
  }
  if(copied)$('share-status').replaceChildren(icon('check'),native?'Link copied. Open it on your computer.':'Plan link copied');
  else selectLink();
  if(review)linkBox.scrollIntoView({block:'nearest'});
 }
 function loadHash(){
  const q=new URLSearchParams(location.hash.slice(1));
  const size=q.get('size')||new URLSearchParams(location.search).get('size')||'';
  const t=names.indexOf(size.replace('-',' '));
  let wanted,platformsWanted=targets,valid=true;
  if(q.has('pick')||q.has('omit')||q.has('systems')){
   const set=new Set((q.get('pick')??q.get('omit')??'').split(',').filter(Boolean));
   const os=q.has('systems')?q.get('systems').split(','):targets;
   if(q.get('edition')!==edition||Array.from(set).some(x=>!map.has(x))||os.some(x=>!targets.includes(x))||os.length!==new Set(os).size||q.has('pick')&&q.has('omit')){
    valid=false;tip('This shared plan uses a different catalog. Showing the standard preset.')
   }else{
    if(q.has('pick')||q.has('omit'))wanted=q.has('pick')?set:new Set(groups.filter(g=>!set.has(g.id)).map(g=>g.id));
    platformsWanted=os;
   }
  }
  targetSystems(platformsWanted);
  applyTier(t>0?t:3,wanted);
  if(valid&&q.has('size')&&t>0){tip('Plan restored · '+bytes(total(planned())));restored=true}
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
 function browseFiles(g){
  $('file-title').textContent=g.title;
  $('files').showModal();$('files').scrollTop=0;refreshBottom();
  displayFiles([g],'file');
 }
 async function displayFiles(chosen,prefix){
  const key=currentFiles={},search=$(prefix+'-search'),rows=$(prefix+'-rows'),next=$('next-'+(prefix==='file'?'files':'review')),note=$(prefix+'-count');
  search.value='';search.oninput=null;
  rows.replaceChildren();next.hidden=true;
  note.textContent='Checking catalog…';
  try{
   const data=await details();
   if(currentFiles!==key)return;
   const files=chosen.flatMap(g=>{
    const entry=data.get(g.id);
    return entry.files.filter(f=>matchesOS(f)).map(f=>({f,source:entry.sources[f.source],hasMirror:g.tags.includes('source:modelscope')}));
   });
   let limit=40;
   function renderFiles(){
    const q=normalized(search.value).trim().split(/\s+/).filter(Boolean);
    const found=q.length?files.filter(({f,source})=>{
     const text=normalized([f.path,f.url,source.name,f.name||'',...f.tags,...lockNames(f),f.sha256,f.cid||'',...(f.mirrors||[])].join(' '));
     return q.every(t=>text.includes(t));
    }):files;
    note.textContent=number(found.length)+' of '+number(files.length)+(files.length===1?' file · ':' files · ')+bytes(found.reduce((n,{f})=>n+f.size,0));
    rows.replaceChildren();
    for(const {f,source,hasMirror} of found.slice(0,limit)){
     const item=el('div','file-row'),top=el('div','file-top');
     top.append(el('strong','',f.path),el('span','',bytes(f.size)));
     const hash=el('div','file-hash');hash.append(el('code','',f.sha256));
     const actions=el('div','file-actions');
     const copy=button('Copy SHA-256','',async()=>{
      try{await navigator.clipboard.writeText(f.sha256);copy.textContent='Copied'}catch{copy.textContent='Select the hash above'}
     });
     actions.append(external(new URL(f.url).hostname,f.url),copyButton('Copy link',f.url),copy);
     for(const mirror of f.mirrors||[])actions.append(external('Mirror · '+new URL(mirror).hostname,mirror));
     if(f.cid)actions.append(copyButton('Copy IPFS CID',f.cid));
     if(hasMirror&&!f.mirrors?.length)hash.append(el('span','missing-mirror','Publisher only on HTTPS'));
     if(!offline){
      // Pass the public catalog path only. A local drive and plan stay private.
      const params=new URLSearchParams({
       template:'broken-file.yml',
       version:release.version+' ('+edition+')',
       collection:f.path
      });
      const report=external('Report a problem','https://github.com/v-e-r-n-e/soverne/issues/new?'+params);
      report.className='report';
      actions.append(report);
     }
     if(prefix==='review'){
      const info=el('details','file-info');
      info.append(el('summary','','File details'),el('p','asset-tags',source.name+' · '+source.rights),el('code','file-url',f.url),hash);
      item.append(top,actions,info);
     }else item.append(top,el('p','asset-tags',[...f.tags,...lockNames(f)].join(' · ')),hash,actions);
     rows.append(item);
    }
    next.hidden=found.length<=limit;
   }
   search.oninput=()=>{limit=40;renderFiles()};
   next.onclick=()=>{limit+=40;renderFiles()};
   renderFiles();
  }catch(err){if(currentFiles===key)note.textContent=err.message}
 }

function initPlatform(){
  const ua=navigator.userAgent;
  const mobile=/Android|iPhone|iPad/i.test(ua)||(navigator.platform==='MacIntel'&&navigator.maxTouchPoints>1);
  let suggested=mobile?'':/Windows/.test(ua)?'windows-amd64':/Macintosh/.test(ua)?'darwin-arm64':/Linux/.test(ua)?(/aarch64|arm64/i.test(ua)?'linux-arm64':'linux-amd64'):'';
  $('os').add(new Option('Choose a computer…',''));
  for(const b of release.binaries)$('os').add(new Option(b.label,b.id));
  $('os').value=suggested;
  if(mobile&&!offline){
   onPhone=true;
   document.body.classList.add('on-phone');
   $('share').className='primary';
   $('share').setAttribute('aria-label','Send this plan to a computer');
   $('share').querySelector('span').textContent='Send to computer';
   const quick=document.querySelector('.bottom [data-build]');
   quick.className='quiet';
   quick.setAttribute('aria-label','Review files');
   quick.replaceChildren(icon('glass'));
   $('send-plan').hidden=$('send-note').hidden=false;
   $('download-note').hidden=true;
   $('send-plan').onclick=()=>share(true);
   $('phone-review').onclick=()=>showBundle(false);
  }
  if(offline)$('download-note').hidden=true;
  currentOS=/Android/i.test(ua)?'android':suggested.split('-')[0].replace('darwin','macos');
 }
 function showLaunch(b,name){
  const win=b.id.startsWith('windows');
  const launch=$('launch');
  launch.textContent=win?'After verifying the download, double-click the .exe file or run it from PowerShell in its folder.':'After verifying the download, open a terminal in its folder and run this command.';
  const cmd=win?'.\\'+name:'chmod +x ./'+name+' && ./'+name;
  launch.append(el('pre','',cmd),copyButton('Copy command',cmd));
 }
 const buildInfo=()=>release.binaries.find(b=>b.id===$('os').value);
 function updateOS(){
  const b=buildInfo();
  $('post').hidden=true;$('action-result').textContent='';
  $('download').disabled=!b;
  $('download').querySelector('use').setAttribute('href',onPhone&&!b?'#link':'#down');
  $('download').querySelector('span').textContent=b?'Download ZIP · '+bytes(b.size):'Download ZIP';
  $('release-hash').textContent=b?'Program SHA-256\n'+b.sha256:'';
  $('os-tip').textContent=!b?'Use a desktop or laptop to run Soverne. You can save a plan on mobile.':b.id==='darwin-amd64'?'For Intel Macs. The included llama.cpp Mac runtime is Apple silicon only. Test an Intel-compatible runtime separately.':b.id==='darwin-arm64'?'For Macs with an Apple chip. Check About This Mac. macOS may block unsigned programs.':b.id.startsWith('windows')?'For Windows. Check System type in Settings → System → About. Windows may flag unsigned programs.':'For a 64-bit Linux system. Check your architecture with uname -m.';
  if(onPhone&&!b){
   $('download').disabled=false;
   $('download').querySelector('span').textContent='Send to computer';
   $('os-tip').textContent='Open the link on a computer. To save the program here, choose the computer that will run it.';
  }
  if(offline){
   $('download').disabled=false;
   $('download').querySelector('span').textContent='Save plan JSON';
   $('os-tip').textContent='Find your program in the release folder of the recovery pack.';
   if(b){
    const link=el('a','','Save Soverne for '+b.label);
    link.href='release/'+b.url.split('/').pop();link.download=b.id.startsWith('windows')?'soverne.exe':'soverne';
    $('os-tip').append(' ',link);
   }
  }
 }
 function showBundle(isTrial){
  hideLink();
  dialogGeneration++;
  const gs=isTrial?trial:planned();
  if(!gs.length)return;
  const id=isTrial?'trial':changed()?'custom':names[tier].replace(' ','-');
  const alt=planSourceInfo(gs);
  activePlan={groups:gs,id,systems:systems.slice(),magnets:alt.links};
  $('alternate-info').textContent=alt.gap?number(alt.gap)+(alt.gap===1?' file has':' files have')+' no HTTPS route outside Hugging Face ('+bytes(alt.bytesMissing)+'). Run plan --no-hf to review availability.':'Every selected file has a listed HTTPS route outside Hugging Face. Use fetch --no-hf to skip Hub hosts.';
  $('magnet-action').hidden=$('peer-hint').hidden=!alt.links.length;
  $('peer-hint').textContent=peerNote+' A torrent may include extra files.';
  document.querySelector('[data-export="magnets"]').textContent='Save '+number(alt.links.length)+(alt.links.length===1?' magnet link':' magnet links');
  const audit=compatibility(gs);
  $('bundle-targets').textContent='Software targets · '+systems.map(k=>platforms[k]).join(', ');
  $('bundle-warning').hidden=!audit.warnings.length;
  const setupLink=el('a','','View setups');
  setupLink.href=offline?'setups.html':'/setups/';
  if(audit.extra&&!audit.otherOS&&!audit.incomplete)setupLink.href+='#ergo-0';
  setupLink.target='_blank';setupLink.rel='noopener';
  $('bundle-warning').replaceChildren(...(audit.warnings.length?[audit.warnings.join(' · ')+' ',setupLink]:[]));
  $('bundle-mode').textContent=isTrial?'Small trial':sizes[tier]+' TB drive'+(changed()?' (custom)':'');
  $('bundle-title').textContent=isTrial?'Trial files':'Your download list';
  const over=total(gs)>sizes[tier]*1e12;
  $('bundle-info').textContent=isTrial?'Open a publisher link below to get a file, or save the list for later.':over?'This selection exceeds the drive size. Reduce it or use a larger drive.':'Open a publisher link to get one file, or save the full list as plain text. No app required.';
  if(isTrial&&systems.length===1&&systems[0]==='android')$('bundle-info').textContent='Data only. Use a desktop computer to download. For Android readers and GGUF apps choose a custom plan.';
  if(offline){
   $('bundle-title').textContent='Save this plan';
   $('bundle-info').textContent='Copy the program for your computer from the release folder. Put soverne-plan.json next to the program. New library files still require access to their publishers.';
  }
  $('bundle-total').textContent=bytes(total(gs));
  $('bundle-count').textContent=number(gs.length);$('bundle-files').textContent=number(count(gs));
  for(const id of ['list-result','meta-result','export-result'])$(id).textContent='';
  $('bulk').open=$('native').open=offline;
  $('bulk').querySelector('summary').textContent=offline?'Use the recovery pack':'Download in bulk';
  $('native').querySelector('summary').textContent=offline?'Save a local plan':'Optional Soverne downloader';
  $('native').querySelector('p').hidden=offline;
  $('share-review').querySelector('span').textContent=onPhone?'Send to computer':'Share plan';
  $('share-review').onclick=()=>share(onPhone,isTrial);
  $('bundle').querySelector('.extras').open=false;
  displayFiles(gs,'review');
  updateOS();
  $('bundle').showModal();$('bundle').scrollTop=0;refreshBottom();
 }
 async function downloadProgram(){
  const plan=activePlan,b=buildInfo();
  if(offline&&plan){
   pack.save('soverne-plan.json',planText(plan.groups,plan.systems),'application/json');
   $('action-result').textContent='Save the plan next to the program.';return;
  }
  if(onPhone&&!b&&plan){await share(true,plan.id==='trial');return}
  if(!b||!plan)return;
  const token=++dialogGeneration;
  $('download').disabled=true;$('os').disabled=true;
  $('action-result').textContent='Checking the downloader…';
  try{
   const base=await pack.fetchChecked(b.url,b.sha256);
   if(token!==dialogGeneration)return;
   const win=b.id.startsWith('windows');
   const zip=pack.bundle(base,win,planText(plan.groups,plan.systems));
   pack.save('soverne-'+plan.id+'-'+b.id+'.zip',zip);
   showLaunch(b,win?'soverne.exe':'soverne');
   $('action-result').textContent='Program checksum verified. Your ZIP includes the selected plan.';
   $('post').hidden=false;
   $('download').querySelector('span').textContent='Download again';
   $('post').scrollIntoView({block:'nearest'});
  }catch(err){$('action-result').textContent=err.message}
  finally{if(token===dialogGeneration){$('download').disabled=false;$('os').disabled=false}}
 }
 async function exportPlan(type){
  const plan=activePlan;if(!plan)return;
  if(type==='magnets'){
   if(plan.magnets.length)pack.save('soverne-'+plan.id+'-magnets.txt',plan.magnets.join('\n')+'\n','text/plain');
   return;
  }
  if(type==='plan'){
   pack.save('soverne-plan.json',planText(plan.groups,plan.systems),'application/json');
   return;
  }
  const result=$(type==='links'?'list-result':type==='meta4'?'meta-result':'export-result');
  result.textContent='Checking the file list…';
  try{
   const data=await details();
   if(plan!==activePlan)return;
   if(type==='links'||type==='meta4'){
    const files=plan.groups.flatMap(g=>data.get(g.id).files.filter(f=>matchesOS(f,plan.systems)));
    if(files.length!==count(plan.groups)||files.reduce((n,f)=>n+f.size,0)!==total(plan.groups))throw new Error('Selection differs from the catalog.');
    const base='soverne-'+plan.id;
    if(type==='links'){
     pack.save(base+'-links.txt',files.map(f=>f.url).join('\n')+'\n');
     result.textContent=number(files.length)+(files.length===1?' link':' links')+' saved as text. No library files downloaded.';
    }else{
     pack.save(base+'.meta4',pack.metalink(files),'application/metalink4+xml');
     result.textContent='List saved. Review '+bytes(total(plan.groups))+' and the destination in your download manager before starting.';
    }
    return;
   }
   const csv=type==='csv',out=csv?['path,bytes,sha256,url,source,revision,rights,tags,environments,mirrors,ipfs_cid,magnets\r\n']:[];
   const quote=v=>'"'+String(v).replaceAll('"','""')+'"';
   for(const group of plan.groups){
    const g=data.get(group.id);
    for(const f of g.files){
     if(!matchesOS(f,plan.systems))continue;
     const src=g.sources[f.source];
     out.push(csv?[f.path,f.size,f.sha256,f.url,src.url,src.version,src.rights,f.tags.join(' '),lockNames(f,plan.systems).join(' '),(f.mirrors||[]).join(' '),f.cid||'',(src.torrents||[]).map(magnet).join(' ')].map(quote).join(',')+'\r\n':f.sha256+'  '+f.path+'\n');
    }
   }
   pack.save('soverne-'+plan.id+(csv?'.csv':'.sha256'),out.join(''),csv?'text/csv;charset=utf-8':'text/plain');
   result.textContent='File list ready. Check your downloads.';
  }catch(e){if(plan===activePlan)result.textContent=e.message}
 }

 all('input[name=target]').forEach(input=>input.onchange=()=>{
  const wanted=all('input[name=target]:checked').map(i=>i.value);
  if(!wanted.length){input.checked=true;tip('Keep at least one operating system.');return}
  targetSystems(wanted);visible=12;render();summary();
 });
 for(const id of filterFields)$(id).onchange=()=>filtersChanged(id);
 all('input[name=capacity]').forEach(i=>i.onchange=()=>applyTier(Number(i.value)));
 $('filter-menu').onclick=()=>filterMenu($('filter-menu').getAttribute('aria-expanded')!=='true');
 $('filters').addEventListener('keydown',event=>{
  if(event.key==='Escape'&&$('filter-menu').offsetWidth){
   filterMenu(false);
   $('filter-menu').focus();
  }
 });
 $('reset').onclick=()=>{targetSystems(targets);applyTier(tier)};
 $('query').oninput=()=>{visible=12;render()};
 $('more').onclick=()=>{visible+=12;render()};
 $('selected-only').onchange=()=>{visible=12;render()};
 $('clear-search').onclick=()=>filterBy('');
 $('toggle-visible').onclick=()=>{
  const clear=results.every(g=>selected.has(g.id));
  if(clear&&!category&&!$('hardware').value&&!$('route').value&&!$('query').value.trim()&&!$('selected-only').checked)selected.clear();
  else results.forEach(g=>clear?selected.delete(g.id):selected.add(g.id));
  render();summary();
 };
 $('speed').oninput=duration;
 $('share').onclick=()=>share(onPhone);
 all('[data-build]').forEach(b=>b.onclick=()=>showBundle(false));
 $('trial').onclick=()=>showBundle(true);
 $('os').onchange=updateOS;
 $('download').onclick=downloadProgram;
 all('[data-export]').forEach(b=>b.onclick=()=>exportPlan(b.dataset.export));
 all('[data-close]').forEach(b=>b.onclick=()=>$(b.dataset.close).close());
 for(const d of all('dialog')){
  d.addEventListener('click',ev=>{if(ev.target===d){const b=d.getBoundingClientRect();if(ev.clientY<b.top||ev.clientX<b.left||ev.clientY>b.bottom||ev.clientX>b.right)d.close()}});
  d.addEventListener('close',()=>{
   if(d.open)return;
   if(d.id==='bundle'){
    hideLink();
    dialogGeneration++;activePlan=null;$('os').disabled=false;
    $('review-rows').replaceChildren();$('review-search').oninput=$('next-review').onclick=null;
   }else{
    $('file-rows').replaceChildren();$('file-search').oninput=$('next-files').onclick=null;
   }
   if(!document.querySelector('dialog[open]'))currentFiles=null;
   refreshBottom();
  });
 }
 window.addEventListener('scroll',refreshBottom,{passive:true});
 window.addEventListener('resize',refreshBottom);
 window.addEventListener('hashchange',()=>{
  if(!location.hash.startsWith('#size=')&&location.hash!=='#trial')return;
  for(const dialog of all('dialog[open]'))dialog.close();
  loadHash();
  if(location.hash==='#trial')showBundle(true);
 });
 if(offline){
  all('[data-build]').forEach(button=>button.lastChild.textContent='Save plan');
 }
 initPlatform();initFilters();loadHash();
 if(location.hash==='#trial')showBundle(true);
 if(location.hash==='#builder')showBundle(false);
})();
