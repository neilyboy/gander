import {useState,useRef,useEffect} from 'react'
import {ChevronsDown,Wifi,ArrowLeft,ArrowRight} from 'lucide-react'
import {Artwork,useArt,IconSpec} from './Artwork'
import './studio.css'

const themes={Midnight:['#0f2127','#87f4ce'],Glacier:['#161e3e','#b0e4ff'],Ember:['#341a20','#ffdb9a']}
export type Design={Names?:Record<string,string>;Palette:keyof typeof themes;Player:string;Order:string[];Clock:boolean;Titles:boolean;Size:number;Gap:number;Radius:number;Accent:string;Icons?:Record<string,IconSpec>;Art?:Record<string,string>}
const first:Design={Palette:'Midnight',Player:'tumbletv',Order:['tumbletv','electriceel'],Clock:true,Titles:true,Size:11,Gap:9,Radius:5,Accent:themes.Midnight[1]}
const builtins:Record<string,string>={cannoli:'Cannoli',jellyfin:'Jellyfin',tumbletv:'TumbleTV',tiviate:'Tiviate',electriceel:'Electric Eel',silo:'Silo',qlauncher:'QLauncher'}
type Row={gaming:boolean;wireguard:boolean;alwaysOn:boolean;lockdown:boolean;home:boolean;versions:Record<string,number>;missing:string[];disabled:string[];free:number;backup:boolean;sweep:Record<string,{label:string;package:string}[]>}
type Box={id:string;name?:string}
type Props={remote?:boolean;exit:()=>void;catalog:{id:string;name:string;enabled:boolean;homeTile?:boolean;kind:string;packageName?:string}[];boxes:Box[];api:(p:string,b:any)=>Promise<any>;family:(d:Design)=>void;repair:(id:string,apps:string[])=>void}
const key='gander.home.v1'
function history():Design[]{
 try{return JSON.parse(localStorage.getItem(key)||'[]').filter((d:Design)=>d.Palette in themes&&/^#[a-f0-9]{6}$/i.test(d.Accent)&&Array.isArray(d.Order)&&d.Order.length>0&&d.Order.length<=16&&new Set(d.Order).size===d.Order.length&&d.Order.every(id=>/^[a-z0-9][a-z0-9_-]{0,47}$/.test(id))&&['tiviate','tumbletv'].includes(d.Player))}catch{return []}
}
export default function Studio({remote,exit,catalog,boxes,api,family,repair}:Props){
 const [saved,save]=useState(history)
 const [d,set]=useState<Design>(remote===undefined?saved[0]||first:{...first,Order:remote?['tumbletv','silo','electriceel']:first.Order})
 const [focus,select]=useState(0)
 const [busy,wait]=useState('')
 const [file,exported]=useState('')
 const [notice,tell]=useState('')
 const [rows,show]=useState<Record<string,Row|string>>({})
 const {paths,error,art,last}=useArt(d,themes[d.Palette][0])
 const selected=d.Order[focus]
 const [query,search]=useState('')
 const rail=useRef<HTMLDivElement>(null)
 useEffect(()=>{const r=rail.current,b=r?.children[focus] as HTMLElement|undefined;if(r&&b)r.scrollLeft=b.offsetLeft-(r.clientWidth-b.clientWidth)/2},[focus,d.Order])
 const labels:Record<string,string>={...Object.fromEntries(catalog.map(a=>[a.id,a.name])),...builtins}
 const choices=catalog.filter(a=>a.enabled&&a.id!=='qlauncher'&&(a.id===d.Player||['silo','electriceel','cannoli','jellyfin'].includes(a.id)||(!Object.prototype.hasOwnProperty.call(builtins,a.id)&&a.homeTile&&a.kind!=='launcher'&&a.packageName)))
 const unavailable=d.Order.filter(id=>!choices.some(a=>a.id===id))
 const titleFor=(id:string)=>({silo:'Movies & TV',electriceel:'YouTube',cannoli:'Games',[d.Player]:'Live TV'}[id]||labels[id]||id).slice(0,32)
 const names=Object.fromEntries(d.Order.map(id=>[id,d.Names?.[id]?.trim()||titleFor(id)]))
 const {Icons,Art,...baseDesign}=d
 const appearance={...baseDesign,Names:names}
 const [sent,report]=useState<Record<string,string>>({})
 async function send(box:Box,reset:boolean,icons=false){
  const title=icons?'Copy '+d.Order.length+' PNG tiles to Downloads':reset?'Restore local colors':'Apply '+d.Palette+' '+d.Accent
  if(!confirm(title+' on '+(box.name||box.id)+'? '+(icons?'Select these images in QLauncher on the TV.':'This does not change the playlist or open the player.')))return
  wait('player')
  try{await api('/api/home/player-style',{ID:box.id,Palette:d.Palette,Accent:d.Accent,Reset:reset,Tiles:icons?{...appearance,Art:art}:undefined});report(s=>({...s,[box.id]:icons?'Verified PNGs in Downloads. Assign them in QLauncher.':title+' · accepted for next open'}))}
  catch(e){report(s=>({...s,[box.id]:(e as Error).message}))}finally{wait('')}
 }
 const change=(patch:Partial<Design>)=>{if(patch.Order)select(i=>Math.min(i,patch.Order!.length-1));set({...d,...patch});exported('');tell('');if(patch.Player||patch.Order)show({})}
 function move(step:number){
  const order=d.Order.slice(),i=focus+step
  order.splice(i,0,...order.splice(focus,1));change({Order:order});select(i)
 }
 async function check(targets:Box[]){
  for(const b of targets){
   wait(b.id)
   let result
   try{result=await api('/api/home/check',{id:b.id,player:d.Player,order:d.Order})}catch(e){result=(e as Error).message}
   show(old=>({...old,[b.id]:result}))
  }
  wait('')
 }
 async function publish(){
  wait('export');tell('')
  try{const f=await api('/api/home/theme',appearance);exported(f.name)}catch(e){tell((e as Error).message)}finally{wait('')}
 }
 return <div className="studio">
 {remote!==undefined?<header className="ovhead"><div><h1>Remote Home preview</h1><p>Starting layout from your plan. Edits here do not change the plan or deploy to TVs.</p></div><button onClick={exit}>Exit preview</button></header>:<header className="ovhead"><div><h1>Gander Home</h1><p>Design a home screen, prepare a new box or check your household TVs.</p></div><button className="primary" disabled={!!busy||!art||!!unavailable.length} onClick={()=>family({...appearance,Art:art})}>Prepare a new box</button></header>}
 <div className="studioGrid"><section>
 <div className="tvMock" style={{background:'radial-gradient(ellipse at 65% 120%, '+d.Accent+'38, transparent 70%),linear-gradient(135deg,'+themes[d.Palette][0]+',#070a10)'}}>
 <header><ChevronsDown color={d.Accent}/>Gander<span/><Wifi/>{d.Clock&&'9:41'}</header>
 <div ref={rail} className={d.Order.length>3?"tileRail":""} style={{gap:d.Gap/4+'cqw'}}>{d.Order.map((id,i)=>{
 return <button key={id} aria-label={names[id]} aria-pressed={focus===i} onFocus={()=>select(i)} onClick={()=>select(i)} onKeyDown={e=>{if(['ArrowLeft','ArrowRight'].includes(e.key)){e.preventDefault();(e.currentTarget.parentElement?.children[(i+(e.key==='ArrowLeft'?d.Order.length-1:1))%d.Order.length] as HTMLElement).focus()}}} style={{fontSize:(d.Order.length>3?'1.8cqw':'2.3cqw'),background:'transparent',color:i===focus?d.Accent:'#d8e1ec',height:13+d.Size*.55+'cqw'}}>{last?.[id]&&<img style={{borderRadius:d.Radius*.45+'cqw'}} src={last[id]} alt=""/>}{d.Titles&&<span>{names[id]}</span>}</button>
 })}</div><footer>{focus+1} / {d.Order.length} · {labels[selected]||selected}</footer></div>
 <div className="card"><div className="buttonrow"><strong>{labels[d.Order[focus]]}</strong><button aria-label="Move earlier" disabled={focus===0} onClick={()=>move(-1)}><ArrowLeft size={16}/></button><button aria-label="Move later" disabled={focus===d.Order.length-1} onClick={()=>move(1)}><ArrowRight size={16}/></button><button disabled={!!busy||d.Order.length===1} onClick={()=>change({Order:d.Order.filter(id=>id!==selected)})}>Remove tile</button></div>
 <label>Tile label<input maxLength={32} value={d.Names?.[selected]??titleFor(selected)} onChange={e=>change({Names:{...d.Names,[selected]:e.target.value}})}/></label>
 <p>Select a tile to customize its artwork. New layouts include icons. Appearance-only themes leave existing app rows and icons untouched.</p>
 {error&&<p role="alert">{error}</p>}
 <Artwork key={selected} id={selected} paths={paths} d={d} url={art?.[selected]} save={spec=>change({Icons:{...Icons,[selected]:spec}})}/>
 <div className="buttonrow"><button disabled={!!busy} onClick={publish}>Create QLauncher theme</button>
 {file&&<a href={'/api/configs/download?app=qlauncher&name='+encodeURIComponent(file)}>Download theme</a>}</div>
 {file&&<p role="status">{file} saved. Back up the launcher in <a href="#configs">Configs</a>, then use <a href="#deploy">Deploy → Send config</a> on one idle TV. Confirm the import on screen.</p>}
 {notice&&<p role="status">{notice}</p>}</div>
 </section>
 <section className="card"><h2>Theme studio</h2>
 <div className="buttonrow">{(Object.keys(themes) as Design['Palette'][]).map(n=><button key={n} aria-pressed={d.Palette===n} onClick={()=>change({Palette:n,Accent:themes[n][1]})}><i style={{background:themes[n][1]}}/>{n}</button>)}</div>
 <label>Live TV player<select disabled={!!busy} value={d.Player} onChange={e=>change({Player:e.target.value,Order:d.Order.map(id=>id===d.Player?e.target.value:id)})}><option value="tumbletv">TumbleTV</option><option value="tiviate">Tiviate</option></select></label>
 <strong>App library · {d.Order.length} / 16</strong>
 <input aria-label="Find apps" placeholder="Find an app…" value={query} onChange={e=>search(e.target.value)}/>
 <div className="tileChoices">{choices.filter(a=>(labels[a.id]+' '+a.id).toLowerCase().includes(query.toLowerCase())).map(({id})=>{
 const on=d.Order.includes(id)
 return <button key={id} aria-pressed={on} disabled={!!busy||(on?d.Order.length===1:d.Order.length>=16)} onClick={()=>{change({Order:on?d.Order.filter(x=>x!==id):[...d.Order,id]});if(!on)select(d.Order.length)}}>{on?'✓ ':'+ '}{labels[id]}</button>
 })}</div>
 <small>Enable more apps in the catalog with “Offer in Home”. Removing a tile here does not uninstall an app.</small>
 {!!unavailable.length&&<p role="alert">Unavailable: {unavailable.join(', ')}. Remove or re-enable before setup.</p>}
 {d.Order.includes('silo')&&<p>Silo is optional. Adding it does not transfer an account. Sign in on the TV.</p>}
 {d.Order.includes('cannoli')&&<p>Android 9+, ARM and 1.5 GiB free required. Pair a Bluetooth gamepad on the TV. No games included.</p>}
 <label>Accent<input type="color" value={d.Accent} onChange={e=>change({Accent:e.target.value})}/></label>
 {([['Size','Card size',5,15],['Gap','Spacing',1,16],['Radius','Corner radius',0,10]] as const).map(([field,label,min,max])=><label key={field}>{label} · {d[field]}<input type="range" min={min} max={max} value={d[field]} onChange={e=>change({[field]:Number(e.target.value)})}/></label>)}
 <div className="buttonrow">{(['Clock','Titles'] as const).map(k=><label className="check" key={k}><input type="checkbox" checked={d[k]} onChange={()=>change({[k]:!d[k]})}/>{k}</label>)}</div>
 <button disabled={!!busy} onClick={()=>{try{const list=[d,...saved].slice(0,20);localStorage.setItem(key,JSON.stringify(list));save(list);tell('Revision saved in this browser.')}catch{tell('Browser storage unavailable.')}}}>Save revision</button>
 {!!saved.length&&<label>Recent designs · this browser<select disabled={!!busy} value="" onChange={e=>{if(e.target.value)change({Names:{},Icons:{},...saved[+e.target.value]})}}><option value="">Restore a revision</option>{saved.map((v,i)=><option key={i} value={i}>{i+1} · {v.Palette} · {labels[v.Player]} · {v.Accent}</option>)}</select></label>}
 {d.Player==='tumbletv'&&<div className="playerSample" style={{background:themes[d.Palette][0]}}><strong style={{color:d.Accent}}>TumbleTV</strong>　Guide　Favorites
 <div><span>News</span><span style={{background:d.Accent,color:parseInt(d.Accent.slice(3,5),16)>135?'#080c13':'white'}}>Evening report</span></div>
 <div><span>Sports</span><span style={{borderLeft:'3px solid '+d.Accent}}>Match highlights</span></div><small>Guide color preview · sample data</small></div>}
 </section></div>
 {remote===undefined&&<section className="card"><div className="buttonrow"><h2>Household compliance</h2><button disabled={!!busy||!boxes.length} onClick={()=>{show({});void check(boxes)}}>Check all TVs</button></div>
 <p>Read-only comparison against QLauncher, {d.Order.map(id=>labels[id]).join(', ')}. Version numbers are installed builds, not update checks. Sign-ins and styling are not verified.</p>
 {!boxes.length&&<p>Add a household TV in Fleet to compare it.</p>}
 {boxes.map(b=>{const row=rows[b.id];return <div className="homeResult" key={b.id}><div className="buttonrow"><strong>{b.name||b.id}</strong><button disabled={!!busy} onClick={()=>check([b])}>{busy===b.id?'Checking…':'Check TV'}</button></div>
 {typeof row==='string'?<p>{row}</p>:row&&<>
 <p>{row.home?'QLauncher Home':'Check Home'} · {row.free<0?'Storage unknown':row.free+' MiB free'} · {row.backup?'Package backup found':'No package backup found'}</p>
 <p>{Object.entries(row.versions).map(([id,v])=>labels[id]+' '+(v||'version unknown')).join(' · ')}</p>
 <details><summary>Gaming and travel readiness</summary>
 <p>Game install requirements: {row.gaming?'met':'not verified or insufficient storage'}. Controller pairing and game performance require a local test.</p>
 <p>WireGuard: {row.wireguard?'enabled':'not detected'} · Always-on WireGuard: {row.alwaysOn?'configured':'not confirmed'} · Block non-VPN traffic: {row.lockdown?'configured':'not confirmed'}.</p>
 <p>Settings only. No tunnel, home route or internet exit has been verified. No connection is created by this check.</p>
 </details>
 {row.missing.includes('cannoli')&&!row.gaming&&<p>Remove Games from this design to review other missing apps on this TV.</p>}
 <div className="buttonrow">
 {!!row.versions.qlauncher&&<button disabled={!!busy||!art} onClick={()=>send(b,false,true)}>Send PNGs to Downloads</button>}
 {d.Player==='tumbletv'&&!!row.versions.tumbletv&&<><button disabled={!!busy} onClick={()=>send(b,false)}>Apply TumbleTV colors</button><button disabled={!!busy} onClick={()=>send(b,true)}>Restore local colors</button></>}
 </div><small role="status">{sent[b.id]||'Color sync requires a compatible player and an idle TV.'}</small>
 {!!row.missing.length&&<button disabled={!!busy||(row.missing.includes("cannoli")&&!row.gaming)} onClick={()=>repair(b.id,row.missing)}>Review install: {row.missing.map(id=>labels[id]).join(', ')}</button>}
 {!!row.disabled.length&&<p>Disabled: {row.disabled.map(id=>labels[id]).join(', ')}. Review in Android Settings.</p>}
 {Object.entries(row.sweep).map(([group,list])=><details key={group}><summary>{{standard:'Bundled apps',optional:'Optional services',other:'Needs review'}[group]} · {list.length}</summary>{list.map(p=><p key={p.package}>{p.label} · {p.package}</p>)}</details>)}
 </>}</div>})}</section>}
 </div>
}
