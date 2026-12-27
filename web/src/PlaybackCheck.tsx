import {useEffect,useRef,useState} from 'react'
import {Activity} from 'lucide-react'
import PlaybackHistory from './PlaybackHistory'

type Reading={state:string;reader?:string;recovery?:Record<string,number>;fps?:number;signal?:number;tunnel?:boolean;errors?:number;parser?:number;streams?:number;eventAge?:number;note?:string;relay?:{packetMS:number;issue:string;issueSec:number;resumed:boolean}}
const issues:Record<string,string>={timeout:'Packet timeout',gap:'Packet gap',connect:'Connection timeout',ended:'Feed ended',interruption:'Feed interrupted'}
const packetAge=(ms:number)=>ms<0?'Waiting':ms<1000?ms+' ms':(ms/1000).toFixed(1)+' s'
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
  }catch(e){const message=(e as Error).message;setError(message);if(!message.startsWith('Setup busy'))setUntil(0)}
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
  <p className="muted">Samples the TV without opening a stream. The 10-minute watch pauses in a hidden tab.</p>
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
   <strong>TumbleTV · last five minutes</strong>
   {current.reader&&<p>Latest parser error: {current.reader} appeared in the trace. This does not identify the cause.</p>}
   {current.recovery?<dl>
    <div><dt>Reconnects started</dt><dd>{current.recovery.retry_started??0}</dd></div>
    <div><dt>Retries avoided</dt><dd>{current.recovery.retry_avoided??0}</dd></div>
    <div><dt>Player ready after retry</dt><dd>{current.recovery.retry_ready??0}</dd></div>
    <div><dt>Retry limit reached</dt><dd>{current.recovery.retry_limit??0}</dd></div>
   </dl>:<p>No recovery events observed. Older builds do not report retries.</p>}
   <strong>ChanMesh · login activity</strong>
   <p>{current.note||'Relay status unavailable. TV measurements are independent.'}</p>
   {current.relay&&<dl>
    <div><dt>Last packet</dt><dd>{packetAge(current.relay.packetMS)}</dd></div>
    <div><dt>Latest relay event</dt><dd>{current.relay.issue?issues[current.relay.issue]+' · '+current.relay.issueSec+'s ago':'None reported'}</dd></div>
    {current.eventAge!=null&&<div><dt>Latest TV error</dt><dd>{current.eventAge}s ago</dd></div>}
   </dl>}
   <small>Relay data belongs to the login, not necessarily this TV. Errors cover up to five minutes. Counts overlap across checks.</small>
   {current.state==='No frame advance sampled'&&<p className="warnline">A paused picture can look like a stall. Check again during playback.</p>}
   {rows.length>1&&<details><summary>{rows.length} samples this visit</summary>{rows.map(r=><small key={r.at}>{time(r.at)} · {r.state}{r.fps?' · '+r.fps+' fps':''} · {r.errors??'?'} player / {r.parser??'?'} parser errors{r.relay?' · Packet: '+packetAge(r.relay.packetMS)+(r.relay.issue?' · '+issues[r.relay.issue]:''):''}</small>)}</details>}
  </div>}
  <PlaybackHistory address={address} api={api}/>
 </div>
}
