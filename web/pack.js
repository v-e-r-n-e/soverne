/* Append a plan or the verified platform kits to a single-disk ZIP32 release.
   Retain the publisher archive's original compressed bytes and mode bits. */
'use strict';
window.SovereignPack=(()=>{
 const table=Uint32Array.from({length:256},(_,x)=>{
   for(let i=0;i<8;i++)x=x&1?(x>>>1)^0xedb88320:x>>>1;
   return x>>>0;
 });
 const encode=s=>new TextEncoder().encode(s);
 function crc32(bytes){
   let crc=0xffffffff;
   for(const n of bytes)crc=(crc>>>8)^table[(crc^n)&255];
   return (crc^0xffffffff)>>>0;
 }
 async function digest(bytes){
   const hash=new Uint8Array(await crypto.subtle.digest("SHA-256",bytes));
   return [...hash].map(n=>n.toString(16).padStart(2,'0')).join('');
 }
 async function fetchChecked(url,expected){
   if(!window.crypto?.subtle)throw new Error("Open this site over HTTPS to verify downloads.");
   const response=await fetch(url,{credentials:'omit',referrerPolicy:'no-referrer'});
   if(!response.ok)throw new Error("Download unavailable. Retry or use All downloads.");
   const bytes=await response.arrayBuffer();
   if(await digest(bytes)!==expected)throw new Error("Checksum mismatch. Refresh the page and retry.");
   return bytes;
 }
 function appendFiles(buffer,files){
   const bytes=new Uint8Array(buffer),head=new DataView(buffer),end=bytes.length-22;
   if(end<0||head.getUint32(end,true)!==0x06054b50||head.getUint16(end+20,true)!==0)throw new Error("Invalid ZIP footer");
   const current=head.getUint16(end+10,true),cdSize=head.getUint32(end+12,true),pos=head.getUint32(end+16,true);
   if(pos+cdSize!==end||current>64||current<1||head.getUint32(pos,true)!==0x02014b50)throw new Error("Invalid ZIP directory");
   const data=[bytes.subarray(0,pos)],directory=[bytes.subarray(pos,end)];
   let offset=pos,length=cdSize;
   if(files.length<1||files.length>16)throw new Error('Unexpected number of additions');
   for(const file of files){
    if(!/^(sovereign-plan\.json|release\/sovereign-[a-z0-9.-]+\.zip)$/.test(file.name))throw new Error('Invalid file name');
    const name=encode(file.name),payload=file.bytes,crc=crc32(payload);
    if(payload.length>24000000)throw new Error('Unexpected archive size');
   const local=new Uint8Array(30+name.length),central=new Uint8Array(46+name.length);
   const h=new DataView(local.buffer),c=new DataView(central.buffer);
   h.setUint32(0,0x04034b50,true);h.setUint16(4,20,true);
   h.setUint16(12,((2026-1980)<<9)|(12<<5)|18,true);
   h.setUint32(14,crc,true);h.setUint32(18,payload.length,true);h.setUint32(22,payload.length,true);h.setUint16(26,name.length,true);
   local.set(name,30);
   c.setUint32(0,0x02014b50,true);c.setUint16(4,0x0314,true);
   central.set(local.subarray(4,30),6);c.setUint32(38,0o100644<<16,true);
   c.setUint32(42,offset,true);central.set(name,46);
    data.push(local,payload);directory.push(central);
    offset+=local.length+payload.length;length+=central.length;
   }
   const last=bytes.slice(end),e=new DataView(last.buffer);
   e.setUint16(8,current+files.length,true);e.setUint16(10,current+files.length,true);
   e.setUint32(12,length,true);e.setUint32(16,offset,true);
   return new Blob([...data,...directory,last],{type:'application/zip'});
 }
 function build(buffer,plan){
   const bytes=encode(plan);
   if(bytes.length>131072)throw new Error('Plan is too large');
   return appendFiles(buffer,[{name:'sovereign-plan.json',bytes}]);
 }
 function save(name,data,type='text/plain;charset=utf-8'){
   const blob=data instanceof Blob?data:new Blob([data],{type});
   const link=document.createElement('a');
   const url=URL.createObjectURL(blob);
   link.href=url;link.download=name;document.body.append(link);link.click();link.remove();
   setTimeout(()=>URL.revokeObjectURL(url),60000);
 }
 return Object.freeze({fetchChecked,build,appendFiles,digest,save});
})();
