/* Package the unchanged program with a plan, or assemble the recovery archive. */
'use strict';
window.SovernePack=(()=>{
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
   if(pos+cdSize!==end||current>64||(current?head.getUint32(pos,true)!==0x02014b50:end!==0))throw new Error("Invalid ZIP directory");
   const data=[bytes.subarray(0,pos)],directory=[bytes.subarray(pos,end)];
   let offset=pos,length=cdSize;
   if(files.length<1||files.length>16)throw new Error('Unexpected number of additions');
   for(const file of files){
    if(!/^(?:soverne(?:\.exe)?|soverne-plan\.json)$/.test(file.name)&&!/^release\/soverne-(?:(?:darwin|linux)-(?:arm64|amd64)|windows-(?:arm64|amd64)\.exe|source-[0-9.]+\.zip)$/.test(file.name))throw new Error('Invalid file name');
    const name=encode(file.name),payload=file.bytes,crc=crc32(payload);
    if(payload.length>24000000)throw new Error('Unexpected archive size');
   const local=new Uint8Array(30+name.length),central=new Uint8Array(46+name.length);
   const h=new DataView(local.buffer),c=new DataView(central.buffer);
   h.setUint32(0,0x04034b50,true);h.setUint16(4,20,true);
   h.setUint16(12,((2026-1980)<<9)|(12<<5)|18,true);
   h.setUint32(14,crc,true);h.setUint32(18,payload.length,true);h.setUint32(22,payload.length,true);h.setUint16(26,name.length,true);
   local.set(name,30);
   c.setUint32(0,0x02014b50,true);c.setUint16(4,0x0314,true);
   central.set(local.subarray(4,30),6);c.setUint32(38,(/\.(?:zip|json)$/.test(file.name)?0o100644:0o100755)<<16,true);
   c.setUint32(42,offset,true);central.set(name,46);
    data.push(local,payload);directory.push(central);
    offset+=local.length+payload.length;length+=central.length;
   }
   const last=bytes.slice(end),e=new DataView(last.buffer);
   e.setUint16(8,current+files.length,true);e.setUint16(10,current+files.length,true);
   e.setUint32(12,length,true);e.setUint32(16,offset,true);
   return new Blob([...data,...directory,last],{type:'application/zip'});
 }
 // RFC 5854. Plain HTTPS resources only, no dynamic metadata, external
 // entities, peer discovery or executable directives. Keep relative paths.
 function metalink(files){
  const xml=s=>s.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
  const out=['<?xml version="1.0" encoding="UTF-8"?>\n<metalink xmlns="urn:ietf:params:xml:ns:metalink">\n'];
  for(const f of files){
   if(!f.path.split('/').every(p=>/^[a-zA-Z0-9_+.~-]+$/.test(p)&&p!=='.'&&p!=='..')||
      !Number.isSafeInteger(f.size)||f.size<0||!/^[0-9a-f]{64}$/.test(f.sha256))throw new Error('Invalid file metadata.');
   out.push('  <file name="Library/'+xml(f.path)+'">\n    <size>'+f.size+'</size>\n    <hash type="sha-256">'+f.sha256+'</hash>\n');
   [f.url,...(f.mirrors||[])].forEach((url,i)=>{
    const u=new URL(url);
    if(u.protocol!=='https:'||u.username||u.password||/[\x00-\x20]/.test(url))throw new Error('Invalid resource URL.');
    out.push('    <url priority="'+(i+1)+'">'+xml(url)+'</url>\n');
   });
   out.push('  </file>\n');
  }
  out.push('</metalink>\n');
  return out.join('');
 }
 function bundle(program,windows,plan){
   const bytes=encode(plan);
   if(bytes.length>131072)throw new Error('Plan is too large');
   const empty=new ArrayBuffer(22);
   new DataView(empty).setUint32(0,0x06054b50,true);
   return appendFiles(empty,[
    {name:windows?'soverne.exe':'soverne',bytes:new Uint8Array(program)},
    {name:'soverne-plan.json',bytes}
   ]);
 }
 function save(name,data,type='text/plain;charset=utf-8'){
   const blob=data instanceof Blob?data:new Blob([data],{type});
   const link=document.createElement('a');
   const url=URL.createObjectURL(blob);
   link.href=url;link.download=name;document.body.append(link);link.click();link.remove();
   setTimeout(()=>URL.revokeObjectURL(url),60000);
 }
 return Object.freeze({fetchChecked,bundle,metalink,appendFiles,digest,save});
})();
