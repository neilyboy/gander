import {useEffect,useState} from 'react'
import {ArrowLeft,ArrowRight,Check,Plus,X,Save} from 'lucide-react'
import {SlateEditor,builtIn,type BoxTemplate,type Theme} from './Setup'
import './launcher.css'

type Look={theme:Theme;tiles:string[];names?:Record<string,string>}
type Room={name:string;key:string;revision:number;look:Look;previous?:Look;pilot:boolean}
type Library={rooms:Room[];scenes:string[];available:string[];defaults:Theme;proven:Look[]}
type App={id:string;name:string;enabled:boolean;kind:string;packageName?:string}
type Props={catalog:App[];api:(path:string,body?:any)=>Promise<any>;runOp:(path:string,body:any)=>Promise<void>;legacy:()=>void;setup:()=>void}
function differences(a:Look,b:Look){
 const out:string[]=(Object.keys(a.theme) as (keyof Theme)[]).filter(k=>a.theme[k]!==b.theme[k]).map(k=>k==='names'?'labels':k)
 if(a.tiles.join('|')!==b.tiles.join('|'))out.push('app order')
 if(a.tiles.some(id=>b.tiles.includes(id)&&(a.names?.[id]||'')!==(b.names?.[id]||'')))out.push('app names')
 return out
}
export default function Launcher({catalog,api,runOp,legacy,setup}:Props){
 const [lib,setLib]=useState<Library>(),[profiles,setProfiles]=useState<BoxTemplate[]>([])
 const [look,change]=useState<Look>(),[source,setSource]=useState(''),[title,setTitle]=useState('')
 const [focus,setFocus]=useState(0),[screen,setScreen]=useState('home'),[search,setSearch]=useState('')
 const [targets,pick]=useState<string[]>([]),[busy,wait]=useState(false),[note,tell]=useState(''),[error,fail]=useState('')
 const [dirty,mark]=useState(false)
 const [review,showReview]=useState(false)
 useEffect(()=>showReview(false),[look,targets])
 function load(x:Look,label:string){
  if(dirty&&!confirm('Replace your unsaved layout draft?'))return
  change({theme:x.theme,tiles:x.tiles,names:x.names||{}});setSource(label);mark(false);setFocus(0);setScreen('home');pick([]);setSearch('');tell('');fail('');setTitle('')
 }
 useEffect(()=>{
  let active=true
  api('/api/launcher').then((x:Library)=>{
   if(!active)return
   const r=x.rooms.find(b=>b.pilot)||x.rooms[0]
   setLib(x);load(r?.look||{theme:x.defaults,tiles:['tumbletv','silo','electriceel']},r?.name||'Slate defaults')
  }).catch(e=>fail(e.message))
  api('/api/setup/profiles').then(x=>{if(active)setProfiles(x)}).catch(()=>fail('Saved profiles could not be loaded.'))
  return ()=>{active=false}
 },[])
 useEffect(()=>{
  if(!dirty)return
  const guard=(e:BeforeUnloadEvent)=>{e.preventDefault();e.returnValue=''}
  window.addEventListener('beforeunload',guard);return ()=>window.removeEventListener('beforeunload',guard)
 },[dirty])
 if(!lib||!look)return <section className="card" role="status">{error||'Loading saved QLauncher layouts…'}</section>
 const {theme,tiles:ids,names={}}=look
 const label=(id:string)=>builtIn[id]||catalog.find(a=>a.id===id)?.name||id.replace(/^pkg:/,'')
 const tiles=ids.map(id=>({id,name:names[id]??label(id)}))
 const pilots=lib.rooms.filter(r=>r.pilot)
 const pilot=pilots.length===1?pilots[0]:undefined
 const selected=lib.rooms.filter(r=>targets.includes(r.key))
 const changed=selected.filter(r=>differences(look,r.look).length)
 const available=lib.available.includes(theme.scene+'-'+theme.tone)
 const invalid=!ids.length||tiles.some(t=>!t.name.trim()||new TextEncoder().encode(t.name.trim()).length>24||/[|\n\r]/.test(t.name))
 const proven=lib.proven.some(l=>!differences(look,l).length)
 const reuse=proven&&!!pilot&&differences(look,pilot.look).length>0&&!targets.includes(pilot.key)
 const needsPilot=!!pilot&&!proven&&differences(look,pilot.look).length>0&&!targets.includes(pilot.key)
 const choices=catalog.filter(a=>a.enabled&&a.packageName&&!['utility','launcher'].includes(a.kind)&&!ids.includes(a.id)&&[a.name,label(a.id)].join(' ').toLowerCase().includes(search.trim().toLowerCase()))
 function edit(x:Partial<Look>){change({...look!,...x});mark(true);tell('');fail('')}
 function move(step:number){const i=focus+step;if(i<0||i>=ids.length)return;const a=[...ids];[a[i],a[focus]]=[a[focus],a[i]];edit({tiles:a});setFocus(i)}
 function payload(){
  return {theme,tiles:ids,names:Object.fromEntries(tiles.filter(t=>names[t.id]!==undefined).map(t=>[t.id,t.name.trim()]))}
 }
 async function save(){
  const name=title.trim(),exists=profiles.some(p=>p.name.toLowerCase()===name.toLowerCase())
  if(exists){fail('That profile already exists. Use a new name to keep its previous settings.');return}
  wait(true);fail('');tell('')
  try{
   setProfiles(await api('/api/setup/profiles',{action:'create',profile:{...payload(),name,live:false,preview:false,silo:false,reboot:false}}))
   setSource(name);mark(false);tell('Saved “'+name+'” on Gander. No TVs changed.');setTitle('')
  }catch(e){fail((e as Error).message)}finally{wait(false)}
 }
 async function apply(){
  const plan=selected.slice().sort((a,b)=>Number(b.pilot)-Number(a.pilot))
  if(changed.length&&!review){showReview(true);return}
  wait(true)
  try{await runOp('/api/launcher/apply',{look:payload(),verifyOnly:!changed.length,targets:plan.map(({key,revision})=>({key,revision}))})}finally{wait(false);showReview(false)}
 }
 return <div className="overview setup qhome">
  <header className="ovhead"><div><h1>QLauncher Home</h1><p>Design a Slate layout, compare saved rooms and apply it to household TVs.</p></div><button onClick={setup}>Box setup</button></header>
  <div className="qgrid">
   <div>
    <section className="card">
     <div className="qline"><h2>{source}</h2><span className="muted">{dirty?'Unsaved changes':'Saved layout'}</span></div>
     <SlateEditor {...{theme,tiles,focus,setFocus,screen,setScreen}} setTheme={t=>edit({theme:t})} scenes={lib.scenes}/>
     {!available&&<p className="warnline">Preview only until this wallpaper is available on the server.</p>}
    </section>
    <section className="card">
     <div className="qline"><h2>Home row</h2><small>{ids.length} / 12 apps</small></div>
     <div className="qchips">{tiles.map((t,i)=><button aria-pressed={i===focus} key={t.id} onClick={()=>{setFocus(i);setScreen('home')}}>{i+1}. {t.name||'Untitled'}</button>)}</div>
     {tiles[focus]&&<div className="tileEdit"><input aria-label="App label" maxLength={24} value={tiles[focus].name} onChange={e=>edit({names:{...names,[ids[focus]]:e.target.value}})}/>
      <button aria-label="Move left" disabled={!focus} onClick={()=>move(-1)}><ArrowLeft size={16}/></button>
      <button aria-label="Move right" disabled={focus===ids.length-1} onClick={()=>move(1)}><ArrowRight size={16}/></button>
      <button aria-label="Remove shortcut" onClick={()=>{edit({tiles:ids.filter((_,i)=>i!==focus)});setFocus(0)}}><X size={16}/></button></div>}
     {invalid&&<p className="warnline">Choose at least one app. Labels must be 1 to 24 bytes and cannot contain a vertical bar.</p>}
     <label>App library<input type="search" placeholder="Find an app" value={search} onChange={e=>setSearch(e.target.value)}/></label>
     <div className="qchips">{choices.map(a=><button key={a.id} disabled={ids.length>=12} onClick={()=>{edit({tiles:[...ids,a.id]});setFocus(ids.length);setSearch('');setScreen('home')}}><Plus size={14}/>{label(a.id)}</button>)}{!choices.length&&<small>No more matching apps.</small>}</div>
     <small>Shortcuts only. Install missing apps through Box setup.</small>
    </section>
   </div>
   <div>
    <section className="card">
     <h2>Layouts</h2>
     <label>Load a starting point<select value="" onChange={e=>{
      const [kind,n]=e.target.value.split(':');const r=lib.rooms[+n],p=profiles[+n]
      if(kind==='saved')load(r.look,r.name)
      if(kind==='prior'&&r.previous)load(r.previous,r.name+' · Previous')
      if(kind==='profile'&&p.theme&&p.tiles)load({theme:p.theme,tiles:p.tiles,names:p.names},p.name)
     }}><option value="" disabled>Select a layout</option>
      <optgroup label="Saved TVs">{lib.rooms.map((r,i)=><option key={r.key} value={'saved:'+i}>{r.name}</option>)}</optgroup>
      <optgroup label="Profiles · appearance only">{profiles.map((p,i)=>p.theme&&p.tiles?.length?<option key={i} value={'profile:'+i}>{p.name}</option>:null)}</optgroup>
      {lib.rooms.some(r=>r.previous)&&<optgroup label="Previous layouts">{lib.rooms.map((r,i)=>r.previous?<option key={r.key} value={'prior:'+i}>{r.name}</option>:null)}</optgroup>}
     </select></label>
     <label>New profile name<input value={title} maxLength={64} onChange={e=>{setTitle(e.target.value);fail('');tell('')}} placeholder="Household Slate"/></label>
     <button className="wide" disabled={busy||invalid||!title.trim()} onClick={save}><Save size={15}/> Save as new profile</button>
     <p role="status" className={error?'warnline':'muted'}>{error||note||'Saving a profile does not change a TV.'}</p>
    </section>
    <section className="card">
     <div className="qline"><h2>Household TVs</h2><button className="link" disabled={!lib.rooms.length} onClick={()=>pick(targets.length===lib.rooms.length?[]:lib.rooms.map(r=>r.key))}>{targets.length===lib.rooms.length?'Clear':'Select all'}</button></div>
     <p className="muted">Compared with saved layouts, not live screens.</p>
     {lib.rooms.slice().sort((a,b)=>Number(b.pilot)-Number(a.pilot)).map(r=>{
      const diff=differences(look,r.look)
      return <label key={r.key} className="check qroom"><input type="checkbox" checked={targets.includes(r.key)} onChange={e=>pick(e.target.checked?[...targets,r.key]:targets.filter(k=>k!==r.key))}/><span><b>{r.name}{r.pilot?' · Pilot':''}</b><small>{diff.length?'Changes: '+diff.join(', '):'Matches'}</small></span>{!diff.length&&<Check size={16}/>}</label>
     })}
     <p className="muted">{!pilot?'Set GANDER_HOME_PILOT to one saved household TV name.':needsPilot?'Select '+pilot.name+' to test this new layout first.':reuse?'Previously verified on '+pilot.name+'. Only selected TVs will be contacted.':pilot.name+' is checked first. Leave TVs awake on Home. Busy or unverified rooms stop the rollout.'}</p>
     {review&&changed.length>0&&<div className="qreview" role="region" aria-label="Review changes">
      <h3>Replace launcher settings</h3>
      <p>{changed.map(r=>r.name).join(', ')}</p>
      <p>{tiles.map(t=>t.name).join(' · ')}</p>
      <small>Previous saved layouts are kept. Unsaved edits made directly on the TV may be lost. Matching rooms are checked only.</small>
      <button className="wide" onClick={()=>showReview(false)}>Cancel</button>
     </div>}
     <button className="primary wide" disabled={busy||invalid||(!available&&!!changed.length)||!pilot||needsPilot||!selected.length} onClick={apply}>{changed.length?(review?'Apply QLauncher':'Review changes'):'Verify Home'}{selected.length?' · '+(review?changed.length:selected.length):''}</button>
     {!!selected.length&&!changed.length&&<small>Read-only TV check. No layout will be imported.</small>}
     <small>No installs, account changes, VPN edits or reboots.</small>
    </section>
    <button className="link" onClick={legacy}>Legacy tile designer</button>
   </div>
  </div>
 </div>
}
