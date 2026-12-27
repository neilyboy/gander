import {useEffect,useState} from 'react'
import type {Design} from './Studio'

export type IconSpec={name?:string;size?:number;color?:string;upload?:string}
type Paths=Record<string,string>
const defaults:Paths={cannoli:'mdiGamepadVariant',jellyfin:'mdiFilmstrip',tumbletv:'mdiTelevisionPlay',tiviate:'mdiTelevisionPlay',silo:'mdiMovieOpenPlay',electriceel:'mdiYoutube'}
const picks=['mdiTelevisionPlay','mdiTelevisionClassic','mdiBroadcast','mdiSatelliteVariant','mdiMovieOpenPlay','mdiFilmstrip','mdiMovieRoll','mdiTheater','mdiYoutube','mdiPlayBox','mdiPlayCircle','mdiYoutubeTv','mdiGamepadVariant','mdiControllerClassic']
const clean=(s:string)=>s.toLowerCase().replace(/[^a-z0-9]/g,'').replace(/^mdi/,'')
const human=(s:string)=>s.replace(/^mdi/,'').replace(/([a-z])([A-Z])/g,'$1 $2')
const canvas=(w:number,h:number)=>{
 const c=document.createElement('canvas');c.width=w;c.height=h;return c
}
function fit(ctx:CanvasRenderingContext2D,img:ImageBitmap|HTMLImageElement,w:number,h:number){
 const k=Math.min(w/img.width,h/img.height)
 const x=img.width*k,y=img.height*k
 ctx.drawImage(img,(ctx.canvas.width-x)/2,(ctx.canvas.height-y)/2,x,y)
}
async function tile(id:string,d:Design,paths:Paths,base:string){
 const spec=d.Icons?.[id]||{}
 const c=canvas(512,288),ctx=c.getContext('2d')!
 ctx.fillStyle=base;ctx.fillRect(0,0,512,288)
 const grad=ctx.createLinearGradient(0,0,512,288)
 grad.addColorStop(0,'#ffffff0c');grad.addColorStop(1,'#00000040')
 ctx.fillStyle=grad;ctx.fillRect(0,0,512,288)
 const size=288*(spec.size||60)/100
 if(spec.upload?.startsWith('data:image/png;base64,')){
  const im=new Image();im.src=spec.upload;await im.decode();fit(ctx,im,Math.min(480,size*1.75),size)
 }else{
  const p=paths[spec.name||defaults[id]]||paths[defaults[id]]||paths.mdiApps
  ctx.fillStyle=spec.color||d.Accent
  ctx.translate(256-size/2,144-size/2);ctx.scale(size/24,size/24)
  ctx.fill(new Path2D(p))
 }
 return c.toDataURL()
}
export function useArt(d:Design,base:string){
 const [paths,load]=useState<Paths>({})
 const [error,fail]=useState('')
 const [output,render]=useState<{d:Design;art:Paths}>()
 useEffect(()=>{import('@mdi/js').then(m=>{
  const icons:Paths={}
  for(const [k,v] of Object.entries(m))if(k.startsWith('mdi')&&typeof v==='string')icons[k]=v
  load(icons)
 }).catch(()=>fail('Cannot load icon library. Refresh the page.'))},[])
 useEffect(()=>{
  if(!paths.mdiYoutube)return
  let active=true
  const timer=setTimeout(()=>{Promise.all(d.Order.map(async id=>[id,await tile(id,d,paths,base)])).then(entries=>{
   if(active){fail('');render({d,art:Object.fromEntries(entries)})}
  }).catch(()=>{if(active)fail('Could not draw artwork. Reset the selected icon.')})},40)
  return ()=>{active=false;clearTimeout(timer)}
 },[d,paths,base])
 return {paths,error,art:output?.d===d?output.art:undefined,last:output?.art}
}
export function Artwork({id,d,paths,save,url}:{id:string;d:Design;paths:Paths;save:(spec:IconSpec)=>void;url?:string}){
 const [q,query]=useState(''),[count,more]=useState(24),[msg,tell]=useState('')
 const spec=d.Icons?.[id]||{}
 const selected=spec.name||defaults[id]||"mdiApps"
 const names=Object.keys(paths)
 const found=q.trim()?names.filter(n=>clean(n).includes(clean(q))):picks.filter(n=>paths[n])
 async function upload(f?:File){
  if(!f)return
  try{
   if(!['image/png','image/jpeg','image/webp'].includes(f.type)||f.size>4*1024*1024)throw Error()
   const img=await createImageBitmap(f,{resizeWidth:512,resizeQuality:'high'})
   const c=canvas(512,288);fit(c.getContext('2d')!,img,512,288);img.close()
   save({...spec,upload:c.toDataURL()});tell('')
  }catch{tell('Choose a PNG, JPEG or WebP up to 4 MB.')}
 }
 return <div className="art">
 <label>Icon · {spec.upload?'Custom image':human(selected)}
 <input type="search" value={q} placeholder={'Search '+names.length.toLocaleString()+' icons, e.g. mdi:movie-open'} onChange={e=>{query(e.target.value);more(24)}}/></label>
 <div className="glyphs">{found.slice(0,count).map(n=><button key={n} aria-pressed={!spec.upload&&n===selected} title={human(n)} aria-label={human(n)} onClick={()=>save({...spec,name:n,upload:undefined})}><svg viewBox="0 0 24 24"><path fill="currentColor" d={paths[n]}/></svg></button>)}</div>
 {!found.length&&<p>{names.length?'No match. Try a shorter name.':'Loading icons…'}</p>}
 {found.length>count&&<button onClick={()=>more(count+48)}>More results · {found.length-count}</button>}
 <label>Icon size · {spec.size||60}%<input type="range" min="30" max="92" value={spec.size||60} onChange={e=>save({...spec,size:+e.target.value})}/></label>
 <div className="buttonrow">
 {!spec.upload&&<><input type="color" aria-label="Icon color" value={spec.color||d.Accent} onChange={e=>save({...spec,color:e.target.value})}/><button disabled={!spec.color} onClick={()=>save({...spec,color:undefined})}>Follow accent</button></>}
 <button onClick={()=>{save({});query('');tell('')}}>Reset icon</button>
 {url&&<a href={url} download={id+'.png'}>Save PNG</a>}</div>
 <label>Custom artwork<input type="file" accept="image/png,image/jpeg,image/webp" onChange={e=>{void upload(e.target.files?.[0]);e.target.value=''}}/></label>
 {msg&&<p role="alert">{msg}</p>}
 <small>Material Design Icons by <a href="https://pictogrammers.com/library/mdi/" target="_blank" rel="noreferrer">Pictogrammers</a>. Uploaded artwork is flattened to PNG. Review it before sharing.</small>
 </div>
}
