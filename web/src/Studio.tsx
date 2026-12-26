import {useState} from 'react'
import {MonitorPlay,GalleryHorizontal, Zap,ChevronsDown,Wifi,ArrowLeft,ArrowRight} from 'lucide-react'
import './studio.css'

const themes={Midnight:['#0f2127','#87f4ce'],Glacier:['#161e3e','#b0e4ff'],Ember:['#341a20','#ffdb9a']}
export type Design={Palette:keyof typeof themes;Player:string;Order:string[];Clock:boolean;Titles:boolean;Size:number;Gap:number;Radius:number;Accent:string}
const first:Design={Palette:'Midnight',Player:'tumbletv',Order:['tumbletv','silo','electriceel'],Clock:true,Titles:true,Size:11,Gap:9,Radius:5,Accent:themes.Midnight[1]}
const labels:Record<string,string>={tumbletv:'TumbleTV',tiviate:'Tiviate',electriceel:'Electric Eel',silo:'Silo',qlauncher:'QLauncher'}
type Row={home:boolean;versions:Record<string,number>;missing:string[];disabled:string[];free:number;backup:boolean;sweep:Record<string,{label:string;package:string}[]>}
type Box={id:string;name?:string}
type Props={boxes:Box[];api:(p:string,b:any)=>Promise<any>;family:(d:Design)=>void;repair:(id:string,apps:string[])=>void}
const key='gander.home.v1'
function history():Design[]{
 try{return JSON.parse(localStorage.getItem(key)||'[]').filter((d:Design)=>d.Palette in themes&&/^#[a-f0-9]{6}$/i.test(d.Accent)&&d.Order.length===3&&[d.Player,'silo','electriceel'].every(id=>d.Order.includes(id))&&['tiviate','tumbletv'].includes(d.Player))}catch{return []}
}
export default function Studio({boxes,api,family,repair}:Props){
 const [saved,save]=useState(history)
 const [d,set]=useState<Design>(saved[0]||first)
 const [focus,select]=useState(0)
 const [busy,wait]=useState('')
 const [file,exported]=useState('')
 const [notice,tell]=useState('')
 const [rows,show]=useState<Record<string,Row|string>>({})
 const change=(patch:Partial<Design>)=>{set({...d,...patch});exported('');tell('');if(patch.Player||patch.Order)show({})}
 function move(step:number){
  const order=d.Order.slice(),i=focus+step
  order.splice(i,0,...order.splice(focus,1));change({Order:order});select(i)
 }
 async function check(targets:Box[]){
  for(const b of targets){
   wait(b.id)
   let result
   try{result=await api('/api/home/check',{id:b.id,player:d.Player})}catch(e){result=(e as Error).message}
   show(old=>({...old,[b.id]:result}))
  }
  wait('')
 }
 async function publish(){
  wait('export');tell('')
  try{const f=await api('/api/home/theme',d);exported(f.name)}catch(e){tell((e as Error).message)}finally{wait('')}
 }
 return <div className="studio">
 <header className="ovhead"><div><h1>Gander Home</h1><p>Design a home screen, prepare a new box or check your household TVs.</p></div><button className="primary" disabled={!!busy} onClick={()=>family(d)}>Prepare a new box</button></header>
 <div className="studioGrid"><section>
 <div className="tvMock" style={{background:'radial-gradient(ellipse at 65% 120%, '+d.Accent+'38, transparent 70%),linear-gradient(135deg,'+themes[d.Palette][0]+',#070a10)'}}>
 <header><ChevronsDown color={d.Accent}/>Gander<span/><Wifi/>{d.Clock&&'9:41'}</header>
 <div style={{gap:d.Gap/4+'cqw'}}>{d.Order.map((id,i)=>{
 const Icon=id==='silo'?GalleryHorizontal:id==='electriceel'?Zap:MonitorPlay
 return <button key={id} aria-label={labels[id]} aria-pressed={focus===i} onFocus={()=>select(i)} onClick={()=>select(i)} onKeyDown={e=>{if(['ArrowLeft','ArrowRight'].includes(e.key)){e.preventDefault();(e.currentTarget.parentElement?.children[(i+(e.key==='ArrowLeft'?2:1))%3] as HTMLElement).focus()}}} style={{background:i===focus?d.Accent:'#ffffff0c',color:i===focus?'#07151b':d.Accent,borderRadius:d.Radius*.45+'cqw',height:13+d.Size*.55+'cqw'}}><Icon/>{d.Titles&&(id==='silo'?'Library':id==='electriceel'?'Videos':'Live TV')}</button>
 })}</div><footer>{labels[d.Order[focus]]}</footer></div>
 <div className="card"><div className="buttonrow"><strong>{labels[d.Order[focus]]}</strong><button aria-label="Move earlier" disabled={focus===0} onClick={()=>move(-1)}><ArrowLeft size={16}/></button><button aria-label="Move later" disabled={focus===2} onClick={()=>move(1)}><ArrowRight size={16}/></button></div>
 <p>Preview only. Select a tile to reorder it. New boxes receive the icons and layout; existing TVs can receive appearance settings without replacing their app rows.</p>
 <div className="buttonrow"><button disabled={!!busy} onClick={publish}>Create QLauncher theme</button>
 {file&&<a href={'/api/configs/download?app=qlauncher&name='+encodeURIComponent(file)}>Download theme</a>}</div>
 {file&&<p role="status">{file} saved. Back up the launcher in <a href="#configs">Configs</a>, then use <a href="#deploy">Deploy → Send config</a> on one idle TV. Confirm the import on screen.</p>}
 {notice&&<p role="status">{notice}</p>}</div>
 </section>
 <section className="card"><h2>Theme studio</h2>
 <div className="buttonrow">{(Object.keys(themes) as Design['Palette'][]).map(n=><button key={n} aria-pressed={d.Palette===n} onClick={()=>change({Palette:n,Accent:themes[n][1]})}><i style={{background:themes[n][1]}}/>{n}</button>)}</div>
 <label>Live TV player<select disabled={!!busy} value={d.Player} onChange={e=>change({Player:e.target.value,Order:d.Order.map(id=>id===d.Player?e.target.value:id)})}><option value="tumbletv">TumbleTV</option><option value="tiviate">Tiviate</option></select></label>
 <label>Accent<input type="color" value={d.Accent} onChange={e=>change({Accent:e.target.value})}/></label>
 {([['Size','Card size',5,15],['Gap','Spacing',1,16],['Radius','Corner radius',0,10]] as const).map(([field,label,min,max])=><label key={field}>{label} · {d[field]}<input type="range" min={min} max={max} value={d[field]} onChange={e=>change({[field]:Number(e.target.value)})}/></label>)}
 <div className="buttonrow">{(['Clock','Titles'] as const).map(k=><label className="check" key={k}><input type="checkbox" checked={d[k]} onChange={()=>change({[k]:!d[k]})}/>{k}</label>)}</div>
 <button disabled={!!busy} onClick={()=>{try{const list=[d,...saved].slice(0,20);localStorage.setItem(key,JSON.stringify(list));save(list);tell('Revision saved in this browser.')}catch{tell('Browser storage unavailable.')}}}>Save revision</button>
 {!!saved.length&&<label>Recent designs · this browser<select disabled={!!busy} value="" onChange={e=>{if(e.target.value)change(saved[+e.target.value])}}><option value="">Restore a revision</option>{saved.map((v,i)=><option key={i} value={i}>{i+1} · {v.Palette} · {labels[v.Player]} · {v.Accent}</option>)}</select></label>}
 </section></div>
 <section className="card"><div className="buttonrow"><h2>Household compliance</h2><button disabled={!!busy||!boxes.length} onClick={()=>{show({});void check(boxes)}}>Check all TVs</button></div>
 <p>Read-only comparison against QLauncher, {labels[d.Player]}, Silo and Electric Eel. Version numbers are installed builds, not update checks. Sign-ins and styling are not verified.</p>
 {!boxes.length&&<p>Add a household TV in Fleet to compare it.</p>}
 {boxes.map(b=>{const row=rows[b.id];return <div className="homeResult" key={b.id}><div className="buttonrow"><strong>{b.name||b.id}</strong><button disabled={!!busy} onClick={()=>check([b])}>{busy===b.id?'Checking…':'Check TV'}</button></div>
 {typeof row==='string'?<p>{row}</p>:row&&<>
 <p>{row.home?'QLauncher Home':'Check Home'} · {row.free<0?'Storage unknown':row.free+' MiB free'} · {row.backup?'Package backup found':'No package backup found'}</p>
 <p>{Object.entries(row.versions).map(([id,v])=>labels[id]+' '+(v||'version unknown')).join(' · ')}</p>
 {!!row.missing.length&&<button disabled={!!busy} onClick={()=>repair(b.id,row.missing)}>Review install: {row.missing.map(id=>labels[id]).join(', ')}</button>}
 {!!row.disabled.length&&<p>Disabled: {row.disabled.map(id=>labels[id]).join(', ')}. Review in Android Settings.</p>}
 {Object.entries(row.sweep).map(([group,list])=><details key={group}><summary>{{standard:'Bundled apps',optional:'Optional services',other:'Needs review'}[group]} · {list.length}</summary>{list.map(p=><p key={p.package}>{p.label} · {p.package}</p>)}</details>)}
 </>}</div>})}</section>
 </div>
}
