'use strict';
(()=>{
 const button=document.getElementById('save-kit');
 if(!button)return;
 const status=document.getElementById('kit-state');
 const kit=JSON.parse(document.getElementById('kit-config').textContent);
 const label=button.textContent;
 const {save,appendFiles,fetchChecked}=window.SovereignPack;
 button.addEventListener('click',async()=>{
  button.disabled=true;
  try{
   status.textContent='Checking the offline catalog and guides…';
   const base=await fetchChecked(kit.url,kit.sha256);
   const add=[];
   for(const file of kit.add){
    status.textContent='Checking '+(add.length+1)+' of '+kit.add.length+' ZIPs · '+(file.label||'Source');
    const bytes=new Uint8Array(await fetchChecked(file.url,file.sha256));
    add.push({name:'release/'+file.url.split('/').pop(),bytes});
   }
   const zip=appendFiles(base,add);
   save('sovereign-recovery-'+kit.version+'.zip',zip);
   status.textContent='All downloads verified. Extract the recovery ZIP and open START.html.';
  }catch(e){
   status.textContent=e.message+' You can also save the individual files below.';
  }finally{button.disabled=false;button.textContent=label}
 });
})();

