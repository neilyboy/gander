import {useEffect,useState} from 'react'
import {ShieldCheck} from 'lucide-react'

type Room={id:string;name?:string;address:string}
type Baseline={Bundle?:Record<string,string>;Key:string;Reference:string;Digest:string;Version:number;Theme:{scene:string;tone:string;clock:string;shape:string;size:string};Tiles:string[];Names?:Record<string,string>}
type Props={boxes:Room[];revision?:number;source?:Room;api:(path:string,body?:any)=>Promise<any>;notify:(s:string)=>void}
const labels:Record<string,string>={tumbletv:'Live TV',silo:'Silo',electriceel:'YouTube'}

export default function BaselineCard({boxes,revision,source,api,notify}:Props){
 const [base,setBase]=useState<Baseline|null>()
 const [picked,pick]=useState<string[]>([])
 const [rows,setRows]=useState<string[]>([])
 const [review,setReview]=useState(false)
 const [match,setMatch]=useState(false)
 const [clean,setClean]=useState(false)
 const [interrupt,setInterrupt]=useState(false)
 const [legacy,setLegacy]=useState(false)
 function resetMode(){setMatch(false);setClean(false);setInterrupt(false);setLegacy(false);setRows([])}
 const [busy,setBusy]=useState(false)
 const [error,fail]=useState('')
 const [sent,queued]=useState(false)
 useEffect(()=>{api('/api/baseline').then(setBase).catch(e=>fail(e.message))},[])
 useEffect(()=>{setReview(false);pick([]);resetMode()},[base?.Key,revision])
 const rooms=boxes.filter(b=>b.id!==base?.Reference)
 const name=(id:string)=>boxes.find(b=>b.id===id)?.name||id
 async function capture(){
  if(!source||busy||base===undefined)return
  if(base&&!confirm('Replace the saved baseline with '+name(source.id)+'? Existing jobs will keep their original build.'))return
  setBusy(true);fail('');queued(false)
  try{setBase(await api('/api/baseline/capture',{Address:source.address||source.id,Key:base?.Key||''}));notify('Baseline saved locally. No TV changes.')}
  catch(e){fail((e as Error).message)}finally{setBusy(false)}
 }
 async function submit(){
  if(!review||!base||!picked.length||busy)return
  setBusy(true);fail('')
  try{await api('/api/baseline/queue',{Key:base.Key,Revision:revision,Boxes:picked,HomeRows:rows,MatchHome:match,CleanExtras:match&&clean,Interrupt:match&&interrupt,RetireLegacy:match&&legacy});pick([]);resetMode();setReview(false);queued(true)}
  catch(e){fail((e as Error).message)}finally{setBusy(false)}
 }
 return <section className="card baseline">
  <h2><ShieldCheck size={19}/> Household baseline</h2>
  <p className="muted">Pin the installed TumbleTV build and saved scene from one TV. No accounts, VPN settings or Silo sign-ins are copied.</p>
  {base&&<div className="baselineInfo"><img alt="" src={'/slate/'+base.Theme.scene+'.jpg'}/>
   <div><b>{name(base.Reference)} · TumbleTV {base.Version}</b>
   <small>{base.Theme.scene} · {base.Theme.tone} · clock {base.Theme.clock}</small>
   <small>{base.Tiles.map(id=>base.Names?.[id]||labels[id]||id).join(' / ')}</small></div>
   <details><summary>SHA-256</summary><code>{base.Digest}</code></details></div>}
  {!review&&<div className="buttonrow"><button disabled={!source||busy||base===undefined} onClick={capture}>{busy?'Working…':(base?'Refresh':'Capture')+' from '+(source?name(source.id):'selected box')}</button>
  {!source&&<small>Select a previously configured box to capture its baseline.</small>}</div>}
  {base&&!review&&rooms.length>0&&<details className="baselinePick"><summary>Choose TVs for rollout</summary>
    <p>First selected TV goes first. The rest wait for approval in Fleet plans.</p>
    {base.Bundle?<><label className="check"><input type="checkbox" checked={match} onChange={e=>{resetMode();setMatch(e.target.checked)}}/>Match apps and home</label>
    {match&&<><p>Install pinned QLauncher and supported apps, wake the TV and replace its launcher layout. Previous layout settings will be overwritten. No account or tunnel changes.</p>
    <label className="check"><input type="checkbox" checked={clean} onChange={e=>setClean(e.target.checked)}/>Disable eligible factory YouTube, YouTube Music, Play Games, Netflix and Netflix helper</label>
    <label className="check"><input type="checkbox" checked={legacy} onChange={e=>setLegacy(e.target.checked)}/>Disable conflicting Vanilla launcher after verifying QLauncher and stock Home</label>
    <label className="check"><input type="checkbox" checked={interrupt} onChange={e=>setInterrupt(e.target.checked)}/>Interrupt playback now (first attempt within 30 minutes only)</label></>}</>:<p>Refresh from the reference TV at Home to capture compatible app builds.</p>}
    <button disabled={busy} onClick={()=>{pick(picked.length===rooms.length?[]:rooms.map(b=>b.id));setRows([])}}>{picked.length===rooms.length?'Clear selection':'Select all except reference'}</button>
    {rooms.map(b=><div key={b.id} className="baselineRoom">
     <label className="check"><input type="checkbox" disabled={busy} checked={picked.includes(b.id)} onChange={e=>{pick(e.target.checked?[...picked,b.id]:picked.filter(x=>x!==b.id));setRows(rows.filter(x=>x!==b.id))}}/>{name(b.id)}{picked[0]===b.id?' · First TV':''}</label>
     {!match&&picked.includes(b.id)&&<label className="check"><input type="checkbox" disabled={busy} checked={rows.includes(b.id)} onChange={e=>setRows(e.target.checked?[...rows,b.id]:rows.filter(x=>x!==b.id))}/> Also replace home row</label>}
    </div>)}
    <button className="primary" disabled={!picked.length||busy} onClick={()=>{setReview(true);queued(false)}}>Review rollout ({picked.length})</button>
  </details>}
  {base&&review&&<div className="baselinePick"><h3>Review deployment</h3>
   {match&&legacy&&<p>Disable the old Vanilla launcher if its Home button service conflicts. TumbleTV is a separate app.</p>}
   {picked.map((id,i)=><p key={id}><b>{i+1}. {name(id)}</b> · Exact player + scene · {match?'Match apps and replace launcher layout':rows.includes(id)?'Back up and replace home row':'Keep launcher'}</p>)}
   {match&&<p>QLauncher + {base.Tiles.map(id=>base.Names?.[id]||labels[id]||id).join(' / ')} · {clean?'Disable eligible factory extras':'Keep factory apps'} · {interrupt?'Stop playback on first attempt within 30 minutes':'Wait for idle'}. Existing layout will be overwritten.</p>}
   <p>Verified TVs with TumbleTV installed only. Offline TVs retry until cancelled. No downgrades or reboots. {picked.length>1?'The first TV must pass review before the rest proceed.':''}</p>
   <div className="buttonrow"><button disabled={busy} onClick={()=>setReview(false)}>Back</button><button disabled={busy} className="primary" onClick={submit}>Confirm and queue</button></div>
  </div>}
  {sent&&<p role="status">Queued. <a href="#plans/history">Open Fleet plans to track or cancel</a>.</p>}
  {error&&<p role="alert" className="warnline">{error}</p>}
 </section>
}
