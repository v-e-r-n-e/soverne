'use strict';
(()=>{
 const $=id=>document.getElementById(id);
 const query=$('recipe-query'),system=$('recipe-system');
 const normalize=s=>s.toLowerCase().normalize('NFKD').replace(/[‐‑‒–—]/g,'-');
 const items=Array.from(document.querySelectorAll('.model-recipe')).map(el=>({
  el,os:el.dataset.systems.split(' '),text:normalize(el.textContent+' '+el.dataset.tags)
 }));
 function filter(){
  const words=normalize(query.value.trim()).split(/\s+/);
  let shown=0;
  for(const {el,os,text} of items){
   el.hidden=!words.every(term=>text.includes(term))||!!system.value&&!os.includes(system.value);
   if(!el.hidden)shown++;
  }
  $('recipe-count').textContent=shown+(shown===1?' setup':' setups');
  $('recipe-empty').hidden=shown!==0;
 }
 function jump(){
  const el=$(location.hash.slice(1));
  if(!el?.matches('.model-recipe'))return;
  query.value=system.value='';filter();
  el.open=true;
  el.scrollIntoView({block:'start',behavior:'instant'});
 }
 query.addEventListener('input',filter);
 system.addEventListener('change',filter);
 window.addEventListener('hashchange',jump);
 for(const {el} of items){
  const button=el.querySelector('button');
  button.onclick=async()=>{
   const pre=el.querySelector('pre');
   try{
    await navigator.clipboard.writeText(pre.textContent);
    button.textContent='Copied';
   }catch{
    const range=document.createRange();range.selectNodeContents(pre);
    const selection=window.getSelection();selection.removeAllRanges();selection.addRange(range);
    button.textContent='Command selected';
   }
   setTimeout(()=>button.textContent='Copy command',2500);
  };
 }
 filter();jump();
 document.fonts.ready.then(jump);
})();
