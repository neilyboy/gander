import {useEffect,useRef,useState} from 'react'
import {ShieldCheck} from 'lucide-react'

type Room={id:string;name?:string;address:string}
type Baseline={Bundle?:Record<string,string>;Key:string;Reference:string;Digest:string;Version:number;Theme:{scene:string;tone:string;clock:string;shape:string;size:string};Tiles:string[];Names?:Record<string,string>}
type Props={boxes:Room[];revision?:number;source?:Room;api:(path:string,body?:any)=>Promise<any>;notify:(s:string)=>void;pin:string;onPin:(key:string)=>void;onBaseline:(key:string)=>void}
const labels:Record<string,string>={tumbletv:'Live TV',silo:'Silo',electriceel:'YouTube','gander-launcher':'QLauncher'}
type Check={Apps:Record<string,string>;Home:string;Layout:string;Extras:string[]}
type Result={id:string;report?:Check;error?:string}
type Run={At:number;RetriedAt?:number;Recovered?:number;Rooms:Record<string,Check|null>}
type ReleaseRow={ID:string;Tag:string;Asset:string;Pin:string;Digest:string;Status:string;Upstream?:string;PatchStatus?:string}
type AppCheck={Digest:string;Status:string;Saved:number;Release:number;Ready:boolean;Rooms:Record<string,string>}
type Schedule={Key:string;Enabled:boolean;Next:number;RetryAt?:number;Runs:Run[]}
const when=(at:number)=>new Date(at).toLocaleString([],{month:'short',day:'numeric',hour:'numeric',minute:'2-digit'})
function changes(v:Check|null,old:Check|null|undefined){
 if(old===undefined)return ''
 if(!v)return old?'Check unavailable':''
 if(!old)return 'Back online'
 return [...Object.keys(v.Apps).filter(k=>v.Apps[k]!==old.Apps[k]).map(k=>(labels[k]||k)+': '+v.Apps[k]),
 v.Home!==old.Home?'Home: '+v.Home:'',v.Layout!==old.Layout?'Layout: '+v.Layout:'',
 v.Extras.join()!==old.Extras.join()?'Factory extras: '+(v.Extras.join(', ')||'None'):''].filter(Boolean).join(' · ')
}
function verdict(r:Result){
 const v=r.report
 if(!v)return 'Not checked'
 const apps=Object.values(v.Apps)
 if(v.Home!=='Configured'||v.Layout!=='Matches'||v.Extras.length||apps.some(x=>!['Exact','Same version · split','Available'].includes(x)))return 'Review'
 return apps.every(x=>x==='Exact')?'Exact':'Compatible'
}

export default function BaselineCard({boxes,revision,source,api,notify,pin,onPin,onBaseline}:Props){
 const [base,setBase]=useState<Baseline|null>()
 useEffect(()=>onBaseline(base?.Key||''),[base?.Key,onBaseline])
 const [picked,pick]=useState<string[]>([])
 const [rows,setRows]=useState<string[]>([])
 const [review,setReview]=useState(false)
 const [match,setMatch]=useState(false)
 const [clean,setClean]=useState(false)
 const [interrupt,setInterrupt]=useState(false)
 const [legacy,setLegacy]=useState(false)
 function resetMode(){setMatch(false);setClean(false);setInterrupt(false);setLegacy(false);setRows([])}
 const [busy,setBusy]=useState(false)
 const [release,setRelease]=useState<{Tag:string;Digest:string}>()
 const [watch,setWatch]=useState(()=>localStorage.getItem('watchPlayer')==='yes')
 const [releaseError,setReleaseError]=useState('')
 const [pilotStarted,setPilotStarted]=useState(false)
 const [homeID,chooseHome]=useState('')
 const [homeStatus,homeResult]=useState('')
 const [readingHome,readHome]=useState(false)
 useEffect(()=>{chooseHome(base?.Reference||'');homeResult('')},[base?.Key,revision])
 async function inspectVisibleHome(){
  const room=boxes.find(b=>b.id===homeID)
  if(!room||!base||readingHome)return
  readHome(true);homeResult('')
  try{
   const v=await api('/api/live-home',{Address:room.address||room.id,Key:base.Key})
   homeResult(name(room.id)+' · '+when(Date.now())+' · Clock: '+v.Clock+(v.ClockSize?' · '+v.ClockSize+' sp':' · size unavailable')+' · App row: '+v.Row+' ('+v.Visible+'/'+v.Expected+' visible)')
  }catch(e){homeResult(name(room.id)+' · '+(e as Error).message)}finally{readHome(false)}
 }
 const [watchApps,trackApps]=useState(()=>localStorage.getItem('watchBaselineApps')==='yes')
 const [appRows,showApps]=useState<ReleaseRow[]>()
 const [appError,appFail]=useState('')
 const [evidence,saveEvidence]=useState<Record<string,AppCheck>>({})
 const [examining,examine]=useState('')
 useEffect(()=>saveEvidence({}),[base?.Key,revision])
 async function inspectApp(row:ReleaseRow,start=false){
  if(!base||busy||scanning||examining||pilot)return
  if(start&&!confirm('Install '+(labels[row.ID]||row.ID)+' on '+name(base.Reference)+' first? The remaining TVs will wait for approval.'))return
  examine(row.ID);appFail('')
  try{
   const result=await api('/api/app-pilot',{Action:start?'start':'inspect',Key:base.Key,ID:row.ID,Digest:row.Digest,Revision:revision,Boxes:[base.Reference,...rooms.map(b=>b.id)]})
   if(start)setPilotStarted(true)
   else saveEvidence(old=>({...old,[row.ID]:result}))
  }catch(e){appFail((e as Error).message)}finally{examine('')}
 }
 useEffect(()=>{
  showApps(undefined);appFail('')
  if(!base||!watchApps)return
  let current=true
  const check=()=>api('/api/release-review',{Key:base.Key}).then(rows=>{if(current){showApps(rows);appFail('')}}).catch(e=>{if(current){appFail(e.message);showApps(undefined)}})
  check()
  const timer=window.setInterval(check,3600000)
  return ()=>{current=false;clearInterval(timer)}
 },[watchApps,base?.Key])
 const [pilot,setPilot]=useState<{Title:string;Status:string;Note:string}|null>()
 useEffect(()=>{
  if(!base)return
  let current=true
  const refresh=()=>api('/api/player-pilot').then(p=>{if(current)setPilot(p)}).catch(()=>{})
  refresh()
  const timer=window.setInterval(refresh,15000)
  return ()=>{current=false;clearInterval(timer)}
 },[base?.Key,pilotStarted])
 useEffect(()=>{
  setRelease(undefined);setPilotStarted(false);setReleaseError('')
  if(!base||!watch)return
  let current=true
  const check=()=>api('/api/player-candidate',{Action:'check',Key:base.Key}).then(r=>{
   if(current){setRelease(r);setReleaseError('')}
  }).catch(e=>{if(current)setReleaseError(e.message)})
  check()
  const timer=window.setInterval(check,3600000)
  return ()=>{current=false;clearInterval(timer)}
 },[watch,base?.Key])
 async function startPilot(){
  if(!base||!release||busy||scanning)return
  setBusy(true);setReleaseError('')
  try{
   await api('/api/player-candidate',{Action:'pilot',Key:base.Key,Digest:release.Digest,Revision:revision,Boxes:[base.Reference,...rooms.map(b=>b.id)]})
   setPilotStarted(true)
  }catch(e){setReleaseError((e as Error).message)}finally{setBusy(false)}
 }
 const [error,fail]=useState('')
 const [sent,queued]=useState(false)
 const [checks,setChecks]=useState<Result[]>([])
 const [schedule,setSchedule]=useState<Schedule>()
 const [saving,setSaving]=useState(false)
 const [historyError,setHistoryError]=useState(false)
 useEffect(()=>{
  setSchedule(old=>old?.Key===base?.Key?old:undefined)
  if(!base)return
  let alive=true,timer:number
  async function load(){
   let delay=60000
   try{
    const s:Schedule=await api('/api/monitor')
    if(!alive)return
    if(s.Key!==base?.Key)throw Error()
    setSchedule(s);setHistoryError(false)
    if(s.Enabled&&Math.min(s.Next,s.RetryAt||Infinity)<=Date.now())delay=10000
   }catch{if(alive)setHistoryError(true)}
   if(alive)timer=window.setTimeout(load,delay)
  }
  if(!saving)load()
  return ()=>{alive=false;clearTimeout(timer)}
 },[base?.Key,saving])
 async function toggle(){
  if(!schedule||saving)return
  setSaving(true)
  try{setSchedule(await api('/api/monitor',{Key:schedule.Key,Enabled:!schedule.Enabled}))}
  catch(e){notify((e as Error).message)}finally{setSaving(false)}
 }
 const [scanning,scan]=useState(false)
 const [stamp,setStamp]=useState('')
 const active=useRef(0)
 const picker=useRef<HTMLDetailsElement>(null)
 useEffect(()=>{setChecks([]);setStamp('');scan(false);return ()=>{active.current++}},[base?.Key,revision])
 async function verify(){
  if(!base||busy||scanning)return
  const gen=++active.current
  scan(true);setChecks([]);setStamp('')
  for(const b of boxes){
   const row:Result={id:b.id}
   try{row.report=await api('/api/setup/audit',{Address:b.address||b.id,Baseline:base.Key})}
   catch(e){row.error=(e as Error).message}
   if(active.current!==gen)return
   setChecks(old=>[...old,row])
  }
  setStamp(new Date().toLocaleTimeString([],{hour:'numeric',minute:'2-digit'}));scan(false)
 }
 const differences=checks.filter(r=>r.id!==base?.Reference&&verdict(r)==='Review')
 function selectReview(){
  resetMode();pick(differences.map(r=>r.id));queued(false)
  if(picker.current){picker.current.open=true;picker.current.scrollIntoView({block:'nearest'})}
 }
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
  {base&&<label className="check"><input type="checkbox" checked={!!pin} disabled={!pin&&!!pilot} onChange={e=>onPin(e.target.checked?base.Key:'')}/><span>Use household builds for this deployment<small>Use saved QLauncher and TumbleTV files for the selected features. Installs missing apps only. Different versions stop setup for review. Profiles remember this choice, not specific versions.</small></span></label>}
  {pin&&base&&pin!==base.Key&&<p role="alert">The baseline changed. Clear and reselect household builds.</p>}
  {!review&&<div className="buttonrow">
  {base&&<button className="primary" disabled={busy||scanning||!boxes.length} onClick={verify}>{scanning?'Checking '+Math.min(checks.length+1,boxes.length)+' of '+boxes.length:'Verify household'}</button>}
  <button disabled={!source||busy||scanning||!!pilot||base===undefined} onClick={capture}>{busy?'Working…':(base?'Refresh':'Capture')+' from '+(source?name(source.id):'selected box')}</button>
  {!source&&<small>Select a previously configured box to capture its baseline.</small>}</div>}
  {base&&!review&&<div className="verification">
   <div className="checkHead"><b>App release pilots</b><a href="#plans/history">Fleet history</a></div>
   <label className="check"><input type="checkbox" checked={watch} disabled={busy} onChange={e=>{localStorage.setItem('watchPlayer',e.target.checked?'yes':'no');setWatch(e.target.checked)}}/>Check GitHub for TumbleTV candidates</label>
   <small>Checks on opening Box setup and hourly while open in this browser. No automatic installs.</small>
   {releaseError&&<p role="alert">{releaseError}</p>}
   {pilot&&<p role="status"><b>{pilot.Title}</b> · {pilot.Status==='review'?'Awaiting approval in Fleet history':pilot.Status}<small>{pilot.Note}</small></p>}
   {!pilot&&watch&&release&&<><b>{release.Tag} · {release.Digest===base.Digest?'Matches baseline':'Different build'}</b>
    <details><summary>Release SHA-256</summary><code style={{overflowWrap:'anywhere'}}>{release.Digest}</code></details>
    {release.Digest!==base.Digest&&rooms.length>0&&!pilotStarted&&<>
     <p>Update {name(base.Reference)} when idle. Keep the current APK and verify the new installation. The other {rooms.length} TVs wait for approval in Fleet history.</p>
     <details><summary>Review remaining TVs</summary><p>{rooms.map(b=>name(b.id)).join(' · ')}</p></details>
     <button className="primary" disabled={busy||scanning} onClick={startPilot}>{busy?'Working…':'Start pilot on '+name(base.Reference)}</button>
    </>}
   </>}
   {pilotStarted&&!pilot&&<p role="status">Pilot submitted. Check Fleet history for results and approval.</p>}
   <label className="check"><input type="checkbox" checked={watchApps} onChange={e=>{localStorage.setItem('watchBaselineApps',e.target.checked?'yes':'no');trackApps(e.target.checked)}}/>Track launcher and other home apps</label>
   <small>Compares saved files with published GitHub checksums on opening and hourly while open. A different file is not necessarily an upgrade. No APK downloads or installs.</small>
   {watchApps&&appError&&<p role="alert">{appError}</p>}
   {watchApps&&!appError&&!appRows&&<small>Checking releases…</small>}
   {watchApps&&appRows?.map(row=>{const check=evidence[row.ID];return <details className="checkRoom" key={row.ID}>
    <summary><b>{base.Names?.[row.ID]||labels[row.ID]||row.ID}</b><span data-state={row.Status==='Different file'||row.PatchStatus?.startsWith('Upstream differs')?'Review':''}>{row.Status}{row.PatchStatus?.startsWith('Upstream differs')?' · Patch review':''}</span></summary>
    {row.PatchStatus&&<p>Upstream QLauncher {row.Upstream||'unknown'} · {row.PatchStatus}</p>}
    <dl>{[['Release',row.Tag],['File',row.Asset],['Published SHA-256',row.Digest],['Saved SHA-256',row.Pin]].map(([label,value])=>value&&<div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
    {row.ID==='gander-launcher'&&<small>Keep the Gander build for the custom clock layout. Verify signing compatibility before replacing it.</small>}
    {row.ID==='silo'&&<small>Compares the saved APK only. Split installs may use a different signing key.</small>}
    {row.Pin&&row.Digest&&['silo','electriceel','gander-launcher'].includes(row.ID)&&<>
     <button disabled={busy||scanning||!!examining||!!pilot} onClick={()=>inspectApp(row)}>{examining===row.ID?'Checking…':row.Digest===row.Pin?'Verify signature and TVs':'Download and check compatibility'}</button>
     {check&&check.Digest===row.Digest&&<div role="status">
      <p>{check.Status} · build {check.Saved}{check.Saved!==check.Release?' → '+check.Release:''}</p>
      <dl>{Object.entries(check.Rooms).map(([id,status])=><div key={id}><dt>{name(id)}</dt><dd>{status==='Same version · split'?'Split install · manual review':status}</dd></div>)}</dl>
      {row.ID==='gander-launcher'&&<small>Leave the TV on Home. With an existing QLauncher override, Gander may re-enable a disabled stock system launcher for recovery. It checks Home routing, the full app row, clock side and the new build’s 24 sp setting.</small>}
      {check.Ready&&!pilot&&rooms.length>0?
       <><small>Install in place at Home. {rooms.length} other TVs wait for approval. No uninstall or account reset.</small>
       <button disabled={busy||scanning||!!examining} onClick={()=>inspectApp(row,true)}>Start app pilot on {name(base.Reference)}</button></>:
       <small>{row.Pin===row.Digest?'Already pinned. No installation needed.':'No automatic installation. Review version, signature and room results.'}</small>}
     </div>}
    </>}
   </details>})}
  </div>}
  {base?.Bundle&&!review&&<details className="verification">
   <summary>Check visible Home screen</summary>
   <small>Leave the TV on QLauncher. Checks clock side, reported size on supported builds and visible app order. No screenshot, wake, remote input or changes.</small>
   <div className="buttonrow">
    <select aria-label="TV to check" disabled={readingHome} value={homeID} onChange={e=>{chooseHome(e.target.value);homeResult('')}}>{boxes.map(b=><option key={b.id} value={b.id}>{name(b.id)}</option>)}</select>
    <button disabled={!homeID||busy||readingHome||scanning||!!examining} onClick={inspectVisibleHome}>{readingHome?'Reading Home…':'Check visible layout'}</button>
   </div>
   <p role="status">{homeStatus}</p>
  </details>}
  {base&&!review&&historyError&&<p role="alert">Scheduled history unavailable. Reload to check the baseline.</p>}
  {base&&!review&&schedule&&<div className="verification">
   <div className="checkHead"><b>Automatic checks</b><button disabled={saving||busy} onClick={toggle}>{schedule.Enabled?'Pause checks':'Enable checks'}</button></div>
   <small>{schedule.Enabled?(schedule.Next>Date.now()?'Next check '+when(schedule.Next):'Check due · waiting for results'):'Paused'} · Every 12 hours, read-only. Last 28 runs stored locally.</small>
   {schedule.Enabled&&!!schedule.RetryAt&&<p role="status">Unavailable TVs only: one automatic retry at {when(schedule.RetryAt)}. No wake or installation.</p>}
   {!!schedule.Runs[0]?.RetriedAt&&<small>Retried {when(schedule.Runs[0].RetriedAt)} · {schedule.Runs[0].Recovered||0} back online</small>}
   {schedule.Runs.slice(0,1).map((run,i)=>{
    const entries=Object.entries(run.Rooms)
    const rows=entries.map(([id,v])=>({id,status:verdict({id,report:v||undefined}),change:changes(v,schedule.Runs[i+1]?.Rooms[id]),v}))
    const summary=['Exact','Compatible','Review','Not checked'].map(s=>{const n=rows.filter(r=>r.status===s).length;return n?n+' '+s.toLowerCase():''}).filter(Boolean).join(' · ')
    return <details className="checkRoom" key={run.At}><summary><b>{when(run.At)}</b><span data-state={rows.some(r=>r.status==='Review')?'Review':''}>{summary||'No current TVs'}</span></summary>
     <dl>{rows.map(({id,status,change,v})=><div key={id}><dt>{name(id)}</dt><dd>{status}
      {change&&<small>{change}</small>}
      {!v&&<small>Check power, network and debugging authorization. Use Verify household to check again.</small>}
      {status==='Review'&&v&&<small>{[...Object.entries(v.Apps).filter(([,x])=>!['Exact','Same version · split','Available'].includes(x)).map(([k,x])=>(labels[k]||k)+': '+x),v.Home!=='Configured'?v.Home:'',v.Layout!=='Matches'?v.Layout:'',...v.Extras].filter(Boolean).join(' · ')}</small>}
     </dd></div>)}</dl></details>
   })}
   {schedule.Runs.length>1&&<details><summary>Earlier checks ({schedule.Runs.length-1})</summary>{schedule.Runs.slice(1).map(run=><details key={run.At} className="checkRoom"><summary>{when(run.At)}</summary><dl>{Object.entries(run.Rooms).map(([id,v])=><div key={id}><dt>{name(id)}</dt><dd>{verdict({id,report:v||undefined})}</dd></div>)}</dl></details>)}</details>}
  </div>}
  {base&&!review&&(scanning||checks.length>0)&&<div className="verification">
   <div className="checkHead" aria-live="polite"><b>{scanning?'Checking TVs…':'Checked '+stamp}</b>
    {['Exact','Compatible','Review','Not checked'].map(s=>{const n=checks.filter(r=>verdict(r)===s).length;return n>0&&<span key={s}>{n} {s.toLowerCase()}</span>})}
   </div>
   <progress max={boxes.length||1} value={checks.length} aria-label="TVs checked"/>
   <small>Read-only check of app files, Home routing, saved layout and eligible factory extras. No wake-up, screen capture, account checks or playback tests.</small>
   {checks.map(r=>{const v=r.report,status=verdict(r);return <details key={r.id} className="checkRoom">
    <summary><b>{name(r.id)}{r.id===base.Reference?' · Reference':''}</b><span data-state={status}>{status}</span></summary>
    {v?<dl>{Object.entries(v.Apps).map(([id,val])=><div key={id}><dt>{base.Names?.[id]||labels[id]||id}</dt><dd>{val}</dd></div>)}
     <div><dt>Home route</dt><dd>{v.Home}</dd></div><div><dt>Saved layout</dt><dd>{v.Layout}</dd></div>
     <div><dt>Factory extras</dt><dd>{v.Extras.join(', ')||'None to disable'}</dd></div></dl>:<p>{r.error||'Unable to verify'}</p>}
    </details>})}
   {!scanning&&differences.length>0&&<button disabled={busy} onClick={selectReview}>Select TVs needing review ({differences.length})</button>}
  </div>}
  {base&&!review&&rooms.length>0&&<details ref={picker} className="baselinePick"><summary>Choose TVs for rollout</summary>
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
    <button className="primary" disabled={!picked.length||busy||scanning} onClick={()=>{setReview(true);queued(false)}}>Review rollout ({picked.length})</button>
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
