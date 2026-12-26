import {useEffect,useRef,useState} from 'react'
import {Activity} from 'lucide-react'

type Reading={state:string;fps?:number;signal?:number;tunnel?:boolean;errors?:number;parser?:number;streams?:number}
type Sample=Reading&{at:number}
export default function PlaybackCheck({address,api,disabled}:{address:string;api:(path:string,body:any)=>Promise<Reading>;disabled:boolean}){
 const [rows,setRows]=useState<Sample[]>([])
 const [running,setRunning]=useState(false)
 const [until,setUntil]=useState(0)
 const [error,setError]=useState('')
 const active=useRef(false)
 const current=rows[0]
 async function check(){
  if(active.current||disabled)return
  active.current=true;setRunning(true);setError('')
  try{
   const r=await api('/api/setup/playback',{address})
   setRows(old=>[{...r,at:Date.now()},...old].slice(0,40))
  }catch(e){setError((e as Error).message);setUntil(0)}
  finally{active.current=false;setRunning(false)}
 }
 useEffect(()=>{
  if(!until)return
  const timer=window.setInterval(()=>{
   if(Date.now()>=until){setUntil(0);return}
   if(!document.hidden)void check()
  },15000)
  return ()=>window.clearInterval(timer)
 },[until,disabled])
 const time=(at:number)=>new Date(at).toLocaleTimeString()
 return <div className="fleetAudit playbackCheck">
  <h3><Activity size={16}/> Playback check</h3>
  <p className="muted">Samples the selected TV without opening a stream. Monitoring pauses in a hidden tab.</p>
  <div className="buttonrow">
   <button type="button" disabled={disabled||running||!!until} onClick={()=>void check()}>{running?'Sampling…':'Check playback'}</button>
   <button type="button" disabled={!until&&(disabled||running)} onClick={()=>{if(until)setUntil(0);else{setUntil(Date.now()+600000);void check()}}}>{until?'Stop monitoring':'Watch for 10 min'}</button>
  </div>
  {error&&<p role="alert" className="warnline">{error}</p>}
  {current&&<div className="storageReview" role="status">
   <strong>{current.state}</strong> · {time(current.at)}
   <dl>{[
    ['Video',current.fps?current.fps+' fps':'Unavailable'],
    ['Wi-Fi',current.signal!=null?current.signal+' dBm':'Unavailable'],
    ['VPN interface',current.tunnel==null?'Unknown':current.tunnel?'Up':'Not detected'],
    ['Login streams',current.streams??'Unknown'],
    ['Player errors',current.errors??'Unknown'],
    ['Parser errors',current.parser??'Unknown']
   ].map(([k,v])=><div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
   <small>Errors cover up to five minutes of recent TumbleTV logs. Counts overlap across checks. A shared login can include other rooms.</small>
   {current.state==='No frame advance sampled'&&<p className="warnline">A paused picture can look like a stall. Check again during playback.</p>}
   {!!current.parser&&<p className="warnline">The player reported a parsing failure. Compare this time with relay incidents in ChanMesh.</p>}
   {rows.length>1&&<details><summary>{rows.length} samples this visit</summary>{rows.map(r=><small key={r.at}>{time(r.at)} · {r.state}{r.fps?' · '+r.fps+' fps':''} · {r.errors??'?'} player / {r.parser??'?'} parser errors</small>)}</details>}
  </div>}
 </div>
}
