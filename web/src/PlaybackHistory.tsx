import {useEffect,useRef,useState} from 'react'

type Retries={Reconnects:number;Avoided:number;Limits:number}
type Hour=Retries&{Ready:number;At:number;Moving:number;Still:number;Unknown:number;RelayGaps:number;ErrorSamples:number;Resumed:number}
type Summary=Retries&{Enabled:boolean;Last:number;Status:string;Pending:boolean;Moving:number;Still:number;Errors:number;Gaps:number}
type Room={name?:string;id:string;address:string}
export function HouseholdPlayback({boxes,api}:{boxes:Room[];api:(path:string,body?:any)=>Promise<any>}){
 const [open,setOpen]=useState(false)
 const [rows,setRows]=useState<Record<string,Summary>>({})
 const [failed,setFailed]=useState(false)
 const [room,pick]=useState('')
 useEffect(()=>{
  if(!open)return
  let active=true
  async function refresh(){
   if(document.hidden)return
   try{const next=await api('/api/setup/playback-summary');if(active){setRows(next);setFailed(false)}}catch{if(active)setFailed(true)}
  }
  void refresh()
  const timer=window.setInterval(refresh,15000)
  return ()=>{active=false;window.clearInterval(timer)}
 },[open])
 const selected=boxes.find(b=>b.id===room)
 return <details className="householdHealth playbackCheck" onToggle={e=>setOpen(e.currentTarget.open)}>
  <summary>Household playback · 24 hours</summary>
  {open&&<>
   <small>Saved controller checks. Select a room to see its history without changing the deployment target.</small>
   {failed?<p className="warnline">Unable to refresh household history.</p>:<div className="healthGrid">{boxes.map(b=>{
    const h=rows[b.id]
    if(!h)return null
    const stale=h.Enabled&&h.Last>0&&Date.now()/1000-h.Last>300
    const status=!h.Enabled?'Off':stale?'Check overdue':h.Pending?'Recheck pending':h.Status||'Waiting'
    return <button key={b.id} type="button" aria-pressed={room===b.id} onClick={()=>pick(room===b.id?'':b.id)}>
     <b>{b.name||'Household TV'}</b>
     <span className={status==='Video advancing'?'advancing':''}>{status}</span>
     <small>{h.Last?stamp(h.Last):'No samples yet'}</small>
     <small>{h.Moving+h.Still?h.Moving+' / '+(h.Moving+h.Still)+' moving':'No measured video'} · {h.Gaps} gap / {h.Errors} error samples</small>
     {!!(h.Reconnects+h.Avoided+h.Limits)&&<small>{h.Reconnects} reconnects · {h.Avoided} avoided · {h.Limits} limits reached</small>}
    </button>
   })}</div>}
   {selected&&rows[selected.id]&&!failed&&<div className="storageReview"><strong>{selected.name||'Household TV'}</strong><PlaybackHistory key={selected.id} address={selected.address||selected.id} api={api}/></div>}
  </>}
 </details>
}
type History={Enabled:boolean;Next:number;Last:number;Status:string;Hours:Hour[]|null;Events:{At:number;Label:string}[]|null;Pending?:string}
const stamp=(n:number)=>new Date(n*1000).toLocaleString(undefined,{month:'short',day:'numeric',hour:'numeric',minute:'2-digit'})
export default function PlaybackHistory({address,api}:{address:string;api:(path:string,body:any)=>Promise<unknown>}){
 const [data,setData]=useState<History>()
 const [busy,setBusy]=useState(false)
 const [error,setError]=useState('')
 const [days,setDays]=useState(1)
 const seq=useRef(0)
 async function load(action='read'){
  if(action==='clear'&&!confirm('Clear this TV’s saved playback history? The monitoring setting will stay unchanged.'))return
  const request=++seq.current
  if(action!=='read')setBusy(true)
  try{
   const result=await api('/api/setup/playback-history',{address,action}) as History
   if(request===seq.current){setData(result);setError('')}
  }catch(e){if(request===seq.current)setError((e as Error).message)}
  finally{if(request===seq.current)setBusy(false)}
 }
 useEffect(()=>{void load();return()=>{seq.current++}},[address])
 useEffect(()=>{
  if(!data?.Enabled||busy)return
  const timer=window.setInterval(()=>{if(!document.hidden)void load()},15000)
  return ()=>window.clearInterval(timer)
 },[data?.Enabled,busy])
 const end=Math.floor(Date.now()/3600000)*3600
 const start=end-(24*days-1)*3600
 const hours=(data?.Hours||[]).filter(h=>h.At>=start&&h.At<=end)
 const events=(data?.Events||[]).filter(e=>e.At>=start).reverse()
 const sum=(k:keyof Hour)=>hours.reduce((n,h)=>n+(h[k]??0),0)
 const count=sum('Moving')+sum('Still')
 return <div className="historyPanel">
  <h3>Local playback history</h3>
  <small>Runs on the controller with this tab closed. Checks TumbleTV about once a minute while open, with one quick recheck after a possible stall.</small>
  {error&&<p className="warnline" role="alert">{error}</p>}
  {data&&<><div className="buttonrow">
   <button type="button" disabled={busy} onClick={()=>void load(data.Enabled?'disable':'enable')}>{data.Enabled?'Pause history':'Enable history'}</button>
   <button type="button" className="link" disabled={busy} onClick={()=>void load()}>Refresh</button>
   {!!data.Last&&<button type="button" className="link danger" disabled={busy} onClick={()=>void load('clear')}>Clear history</button>}
  </div>
  <small role="status">{data.Enabled?'Monitoring':'Off'} · {data.Last?data.Status+' · '+stamp(data.Last):'No saved checks yet'}{data.Pending?' · Recheck pending':''}</small>
  {!!data.Last&&<div className="storageReview">
   <div className="buttonrow">{[1,7].map(d=><button key={d} type="button" aria-pressed={d===days} onClick={()=>setDays(d)}>{d===1?'24 hours':'7 days'}</button>)}</div>
   <dl>{[['Frames advancing',count?sum('Moving')+' / '+count:'No samples'],['Video resumed',sum('Resumed')],['Relay gap samples',sum('RelayGaps')],['Error samples',sum('ErrorSamples')],['Unmeasured',sum('Unknown')]].map(([k,v])=><div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
   <small>Hourly totals, not uptime. Pauses can look like stalls. Login gaps may belong to another room. Error windows can overlap.</small>
   <strong>TumbleTV recovery</strong>
   {sum('Reconnects')+sum('Avoided')+sum('Ready')+sum('Limits')>0?<dl>
    <div><dt>Reconnects started</dt><dd>{sum('Reconnects')}</dd></div>
    <div><dt>Retries avoided</dt><dd>{sum('Avoided')}</dd></div>
    <div><dt>Ready after retry</dt><dd>{sum('Ready')}</dd></div>
    <div><dt>Retry limit reached</dt><dd>{sum('Limits')}</dd></div>
   </dl>:<small>No recovery events observed. Older players do not report them.</small>}
   {!!hours.length&&<details><summary>Hourly breakdown</summary>{[...hours].reverse().map(h=><small key={h.At}>{stamp(h.At)} · {h.Moving} moving · {h.Still} still · {h.Unknown} unknown · {h.RelayGaps} gaps</small>)}</details>}
   {events.length?<details><summary>Recent events ({events.length})</summary>{events.map((e,i)=><small key={i}>{stamp(e.At)} · {e.Label}</small>)}</details>:<small>No events recorded in this period.</small>}
  </div>}
  </>}
 </div>
}
