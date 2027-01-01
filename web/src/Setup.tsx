import {useEffect,useMemo,useState} from 'react'
import {Rocket,ShieldCheck,Tv,Film,Search,ArrowLeft,ArrowRight,X} from 'lucide-react'
import './setup.css'
import BaselineCard from './Baseline'
import PlaybackCheck from './PlaybackCheck'
import {HouseholdPlayback} from './PlaybackHistory'

type Theme={scene:string;tone:string;shape:string;size:string;names:boolean;clock:string}
const sceneAccent:Record<string,string>={ridge:'#B5D6F2',shore:'#88DED8',valley:'#BEDDA2',sienna:'#FFBC91',orbit:'#CABBFF',boreal:'#91E5BC'}
function PlayerPreview({theme,now}:{theme:Theme;now:Date}){
 const [category,categorySet]=useState('All')
 const shows=[['Explore','A walk through the valley','Wild coast'],['Sports','Weekend highlights','Postgame'],['Culture','Inside the studio','Music hour']]
 const accent=theme.tone==='color'?sceneAccent[theme.scene]:theme.tone==='light'?'#DAE4F1':'#F1F2F4'
 const clock=<time>{now.toLocaleTimeString([],{hour:'numeric',minute:'2-digit'})}</time>
 return <div className={'tvPreview guideMock '+theme.tone+' '+theme.size+' '+theme.shape} style={{'--guideAccent':accent} as React.CSSProperties}>
  <img className="wall" src={'/slate/'+theme.scene+'.jpg'} alt=""/><div className="veil"/>
  <div className="guideTop">{theme.clock==='left'&&clock}<b>Live TV</b><span>Guide</span><span>Favorites</span><span>Search</span>{theme.clock==='right'&&clock}</div>
  <div className="guideTitle"><small>NOW PLAYING</small><strong>{(shows.find(r=>r[0]===category)||shows[0])[1]}</strong></div>
  <div className="guideFilters">{['All',...shows.map(r=>r[0])].map(c=><button type="button" key={c} aria-pressed={c===category} onClick={()=>categorySet(c)}>{c}</button>)}</div>
  <div className="guideRows">{shows.filter(r=>category==='All'||r[0]===category).map(r=><div key={r[0]}>{r.map(x=><span key={x}>{x}</span>)}</div>)}</div>
 </div>
}
type Saved={review?:{restart:boolean;tunnel:boolean;silo:boolean;homeChecked:boolean};siloPending?:boolean;extras?:string[];name?:string;theme?:Theme;tiles?:string[];names?:Record<string,string>;vpn?:{route:string;lockdown:boolean};peerName?:string;chanmesh?:{user:string;preview:boolean};siloUrl?:string;siloUser?:string;siloSaved?:boolean;updatedAt?:number}
type Options={scenes:string[];defaults:Theme;themes:boolean;vpnReady:boolean;chanmeshReady:boolean;saved:Record<string,Saved>}
type Box={id:string;address:string;name?:string;chanmeshUser?:string}
type App={id:string;name:string;kind:string;packageName?:string;enabled:boolean}
type Tile={id:string;name:string;label?:string}
const removable:Record<string,string>={"com.google.android.youtube.tv":"Stock YouTube","com.google.android.youtube.tvmusic":"YouTube Music","com.google.android.play.games":"Play Games","com.netflix.ninja":"Netflix","com.netflix.tokenmanager":"Netflix helper","com.instagram.airwave":"Instagram","com.google.android.youtube.tvunplugged":"YouTube TV","com.hulu.livingroomplus":"Hulu","com.haystack.android":"Haystack","com.tubitv":"Tubi","com.amazon.amazonvideo.livingroom":"Prime Video","com.disney.disneyplus":"Disney+"}
type BoxTemplate={reclaim?:string[];name:string;theme?:Theme;tiles?:string[];extras?:string[];names?:Record<string,string>;vpn?:{route:string;lockdown:boolean};live:boolean;preview:boolean;silo:boolean;reboot:boolean;cleanup?:boolean;household?:boolean}
type StorageReview={free:number;apps:string[];writable:string[];disabled:string[];stamp:string;hold?:string}
type Audit={versions:Record<string,number>;launcher:boolean;cleanup:string[];review:string[];storage?:StorageReview}
type AuditRow={address:string;chosen:string[];name:string;report?:Audit;error?:string;layout:string}
const baselineApps:Record<string,string>={'gander-launcher':'QLauncher',tumbletv:'TumbleTV',silo:'Silo',electriceel:'Electric Eel'}
function comparison(row:AuditRow,base:Audit){
 const a=row.report
 if(!a)return row.error
 const differences=Object.entries(baselineApps).flatMap(([id,label])=>{
  const value=a.versions[id],ref=base.versions[id]
  if(value==null)return [label+' missing or disabled']
  if(ref==null)return [label+' not on reference']
  return value===ref?[]:[label+(value>ref?' newer':' older')]
 })
 if(!a.launcher)differences.push('Check default launcher')
 return differences.join(' · ')||'Four app versions and launcher match'
}
function layoutCheck(a?:Saved,b?:Saved){
 if(!a?.theme||!b?.theme||!a.tiles||!b.tiles)return 'No saved layout to compare'
 const equal=(Object.keys(a.theme) as (keyof Theme)[]).every(k=>a.theme![k]===b.theme![k])&&a.tiles.length===b.tiles.length&&a.tiles.every((id,i)=>id===b.tiles![i]&&a.names?.[id]===b.names?.[id])
 return equal?'Saved layout matches':'Saved layout differs'
}

const builtIn:Record<string,string>={tumbletv:'Live TV',tiviate:'Live TV',electriceel:'YouTube',silo:'Silo'}
const glyphs=['tumbletv','tiviate','electriceel','silo','jellyfin','cannoli']
const title=(s:string)=>s[0].toUpperCase()+s.slice(1)
const initials=(name:string)=>{const w=name.split(/[^A-Za-z0-9]+/).filter(Boolean);let t=w.slice(0,2).map(x=>x[0]).join('').toUpperCase()||'?';if(name.trim().endsWith('+')&&t.length<2)t+='+';return t}
const options={
 tone:[['dark','Slate dark'],['light','Slate light'],['color','Color']],
 shape:[['circle','Circles'],['tile','Tiles']],
 size:[['s','Small'],['m','Medium'],['l','Large']],
 names:[['on','Shown'],['off','Hidden']],
 clock:[['left','Left'],['right','Right']],
} as const

function Seg({label,value,items,set}:{label:string;value:string;items:readonly (readonly [string,string])[];set:(v:string)=>void}){
 return <div className="ctl"><span>{label}</span><div className="seg" role="group" aria-label={label}>{items.map(([v,l])=><button type="button" key={v} aria-pressed={value===v} onClick={()=>set(v)}>{l}</button>)}</div></div>
}

export type {Theme,Tile,BoxTemplate}
export {builtIn}
export function SlateEditor({theme,setTheme,tiles,focus,setFocus,screen,setScreen,scenes}:{theme:Theme;setTheme:(v:Theme)=>void;tiles:Tile[];focus:number;setFocus:(i:number)=>void;screen:string;setScreen:(s:string)=>void;scenes:string[]}){
 const cls=['tvPreview',theme.tone,theme.size,theme.shape==='circle'?'round':'',theme.names?'':'nonames',theme.clock==='right'?'clockRight':''].join(' ')
 const now=new Date()
 return <>
      <Seg label="Scene preview" value={screen} items={[[ 'home','QLauncher'],['player','TumbleTV']]} set={setScreen}/>
      {screen==='player'?<><PlayerPreview theme={theme} now={now}/><small>Sample guide only. Try a category to check contrast. No TV or service connection.</small></>:<div className={cls}>
       <img className="wall" src={`/slate/${theme.scene}.jpg`} alt=""/>
       <div className="veil"/>
       <div className="top"><div className="clock"><time>{now.toLocaleTimeString([], {hour:'numeric',minute:'2-digit'}).replace(/\s?[AP]M/i,'')}</time><small>{now.toLocaleDateString([], {weekday:'short',month:'short',day:'numeric'})}</small></div></div>
       <div className="dock" aria-label="Home row">{tiles.map((t,i)=><button type="button" key={t.id} className={'app'+(i===focus?' on':'')} onClick={()=>setFocus(i)} aria-label={t.name}>
        <span className="tile">{glyphs.includes(t.id)?<i style={{WebkitMaskImage:`url(/slate/${t.id}.png)`,maskImage:`url(/slate/${t.id}.png)`}}/>:<b>{initials(t.name||'?')}</b>}</span><em>{t.name}</em></button>)}</div>
      </div>}
      <p className="pick">Your pick: <b>{[title(theme.scene),options.tone.find(o=>o[0]===theme.tone)?.[1],options.shape.find(o=>o[0]===theme.shape)?.[1],options.size.find(o=>o[0]===theme.size)?.[1],'names '+(theme.names?'shown':'hidden'),'clock '+theme.clock].join(' · ')}</b></p>
      <div className="controls">
       <Seg label="Tone" value={theme.tone} items={options.tone} set={tone=>setTheme({...theme,tone})}/>
       <Seg label="Shape" value={theme.shape} items={options.shape} set={shape=>setTheme({...theme,shape})}/>
       <Seg label="Size" value={theme.size} items={options.size} set={size=>setTheme({...theme,size})}/>
       <Seg label="Names" value={theme.names?'on':'off'} items={options.names} set={v=>setTheme({...theme,names:v==='on'})}/>
       <Seg label="Clock" value={theme.clock} items={options.clock} set={clock=>setTheme({...theme,clock})}/>
      </div>
      <h3>Scenery</h3>
      <div className="sceneRow">{(scenes).map(s=><button type="button" key={s} className={'scene '+theme.tone} aria-pressed={theme.scene===s} onClick={()=>setTheme({...theme,scene:s})}><img src={`/slate/${s}.jpg`} alt=""/><span>{title(s)}</span></button>)}</div>
 </>
}

export function SiloApproval({address,target,api,watchUntil=0,confirmed}:{address:string;target?:string;api?:(path:string,body:any)=>Promise<any>;watchUntil?:number;confirmed?:()=>void}){
 const [status,setStatus]=useState('')
 const [checking,setChecking]=useState(false)
 async function check(){
  if(!api||!target||checking)return
  setChecking(true)
  try{const r=await api('/api/setup/silo-status',{address:target});setStatus(r.screen);if(r.screen==='picker')confirmed?.()}
  catch{setStatus('unavailable')}finally{setChecking(false)}
 }
 useEffect(()=>{
  if(!watchUntil||watchUntil<Date.now()||!target||checking||status==='picker'||status==='unavailable'||status==='unknown')return
  const id=setTimeout(()=>{if(!document.hidden)void check()},8000)
  const resume=()=>{if(!document.hidden&&Date.now()<watchUntil)void check()}
  document.addEventListener('visibilitychange',resume)
  return ()=>{clearTimeout(id);document.removeEventListener('visibilitychange',resume)}
 },[target,watchUntil,checking,status])
 let url:URL
 try{url=new URL(address)}catch{return null}
 if(url.protocol!=='https:'||url.username||url.password||url.search||url.hash||address.includes('\\'))return null
 return <div className="ovinfo" aria-live="polite">{status==='picker'?<strong>Signed in. Silo’s profile picker was verified on this TV.</strong>:<><strong>Approve in your browser</strong>
  <p>When the TV shows a code, open Silo on <b>{url.host}</b>. Enter the eight digits there and check the TV and matching words before approving. No phone needed.</p>
  <a href={url.origin+'/activate'} target="_blank" rel="noopener noreferrer" style={{color:'inherit',textDecoration:'underline'}}>Open Silo activation in a new tab</a>
  </>}
  {target&&api&&<div className="buttonrow"><button type="button" disabled={checking} onClick={check}>{checking?'Checking TV…':'Check Silo sign-in'}</button>
  {status==='pending'?'Waiting for approval':status==='busy'?'Box setup still running':status==='unknown'?'Leave Silo on the profile picker to verify.':status==='unavailable'?'Unable to verify the TV on this network.':''}</div>}
 </div>
}

export default function Setup({state,selected,api,runOp,notify,openTab}:{state:{boxes:Box[];catalog:App[];updatedAt?:number};selected:string;api:(path:string,body?:any)=>Promise<any>;runOp:(path:string,body:any)=>Promise<void>;notify:(s:string)=>void;openTab:(t:string)=>void}){
 const [opts,setOpts]=useState<Options>()
 const [profiles,setProfiles]=useState<BoxTemplate[]>([])
 const [draft,setDraft]=useState('')
 const [applied,setApplied]=useState('')
 const [sharedOK,setSharedOK]=useState(false)
 useEffect(()=>{api('/api/setup/profiles').then(setProfiles).catch(e=>notify(e.message))},[])
 const [address,setAddress]=useState(selected||'')
 const [other,setOther]=useState('')
 const [look,setLook]=useState(true)
 const [theme,setTheme]=useState<Theme>({scene:'ridge',tone:'dark',shape:'circle',size:'s',names:true,clock:'left'})
 const [tiles,setTiles]=useState<Tile[]>([{id:'tumbletv',name:'Live TV'},{id:'electriceel',name:'YouTube'}])
 const [found,setFound]=useState<Tile[]>([])
 const [extras,setExtras]=useState<string[]>([])
 const [appFilter,filterApps]=useState('')
 const [focus,setFocus]=useState(0)
 const [screen,setScreen]=useState('home')
 const [vpn,setVpn]=useState(false)
 const [route,setRoute]=useState('home')
 const [lockdown,setLockdown]=useState(false)
 const [live,setLive]=useState(true)
 const [user,setUser]=useState('')
 const [preview,setPreview]=useState(false)
 const [pin,setPin]=useState('')
 const [layoutOnly,setLayoutOnly]=useState(false)
 const [baselineKey,setBaselineKey]=useState('')
 const [pinReport,reportPins]=useState<{key:string;lines:string[];inspected?:string}>()
 const [pairAddress,setPairAddress]=useState('')
 const [pairCode,setPairCode]=useState('')
 async function pairNew(){
  setBusy(true)
  try{await api('/api/family/pair',{pair:pairAddress.trim(),code:pairCode});notify('Paired. Use the connect port on the main Wireless debugging screen.')}
  catch{notify('Check the pairing address and temporary code on the TV.')}
  finally{setPairCode('');setBusy(false)}
 }
 const [checkingPins,checkBusy]=useState(false)
 const [silo,setSilo]=useState(false)
 const [siloUrl,setSiloUrl]=useState('')
 const [reboot,setReboot]=useState(true)
 const [busy,setBusy]=useState(false)
 const [cleanup,setCleanup]=useState(false)
 const [remove,setRemove]=useState<string[]>([])
 const reclaim=cleanup&&remove.length>0?remove:undefined
 const approveRemoval=()=>confirm('Remove eligible apps and erase their local data on '+(state.boxes.find(b=>(b.address||b.id)===target)?.name||target)+'? '+remove.map(id=>removable[id]).join(', ')+'. App data cannot be restored.')
 const [rows,setRows]=useState<AuditRow[]>([])
 const [scanning,setScanning]=useState(false)
 const target=address==='other'?other.trim():address
 const saved=address==='other'?undefined:opts?.saved?.[target]||opts?.saved?.[target+':5555']
 const [finish,setFinish]=useState<{target:string;lines:string[];ok:boolean}>()
 async function verifySaved(){
  setBusy(true);setFinish(undefined)
  try{
   const lines=await api('/api/setup/finish-check',{address:target})
   setFinish({target,lines,ok:true});await load()
  }catch(e){setFinish({target,lines:[(e as Error).message],ok:false})}
  finally{setBusy(false)}
 }
 const reference=state.boxes.find(b=>(b.address||b.id)===target)
 const chosenRooms=rows.filter(r=>r.chosen.length&&r.report?.storage)
 function chooseApps(row:AuditRow,chosen:string[]){
  setRows(old=>old.map(r=>r.address===row.address?{...r,chosen}:r))
 }
 async function cleanRooms(){
  const summary=chosenRooms.map(r=>r.name+': '+r.chosen.map(id=>removable[id]||id).join(', ')).join('\n')
  if(!chosenRooms.length||!confirm('Remove these apps and erase their local data? This uses saved room settings, not draft changes. No account setup or reboot.\n\n'+summary))return
  const rooms=chosenRooms.map(r=>({address:r.address,apps:r.chosen,stamp:r.report!.storage!.stamp}))
  setBusy(true)
  try{await runOp('/api/setup/storage',{rooms});setRows([])}finally{setBusy(false)}
 }
 async function compareFleet(){
  if(!reference)return
  setRows([]);setScanning(true)
  try{
   for(const b of [reference,...state.boxes.filter(x=>x.id!==reference.id)]){
    const address=b.address||b.id
    const row:AuditRow={address,chosen:[],name:b.name||b.id,layout:layoutCheck(opts?.saved?.[address]||opts?.saved?.[address+':5555'],saved)}
    try{row.report=await api('/api/setup/audit',{address})}
    catch(e){row.error=(e as Error).message}
    setRows(old=>[...old,row])
    if(b===reference&&!row.report)break
   }
  }finally{setScanning(false)}
 }
 const load=()=>api('/api/setup').then(setOpts).catch(e=>notify(e.message))
 useEffect(()=>{void load()},[])
 useEffect(()=>{if(opts&&!saved)setTheme(opts.defaults)},[!!opts])
 // A box that was set up before starts from what it was given.
 useEffect(()=>{
  setFound([]);setFinish(undefined)
  setExtras([]);filterApps('')
  setLayoutOnly(false)
  setPin('')
  setCleanup(false);setRemove([]);setRows([])
  setDraft('');setApplied('');setSharedOK(false)
  setFocus(0);setLook(true);setReboot(true)
  setLive(true);setUser(state.boxes.find(b=>(b.address||b.id)===target)?.chanmeshUser||'');setPreview(false);setRoute('home');setLockdown(false)
  setSilo(false);setSiloUrl('');setVpn(false)
  if(opts)setTheme(opts.defaults)
  setTiles([{id:'tumbletv',name:'Live TV'},{id:'electriceel',name:'YouTube'}])
  if(!saved)return
  setExtras(saved.extras||[])
  if(saved.theme)setTheme(saved.theme)
  if(saved.tiles?.length)setTiles(saved.tiles.map(id=>({id,name:saved.names?.[id]||nameOf(id)})))
  setVpn(!!saved.vpn);if(saved.vpn){setRoute(saved.vpn.route);setLockdown(saved.vpn.lockdown)}
  if(saved.chanmesh){setLive(true);setUser(saved.chanmesh.user||'');setPreview(!!saved.chanmesh.preview)}
  setSilo(!!saved.siloUrl);setSiloUrl(saved.siloUrl||'')
 },[target,saved?.updatedAt])
 const catalog=useMemo(()=>state.catalog.filter(a=>a.enabled&&a.packageName&&!['launcher','utility'].includes(a.kind)),[state.catalog])
 function nameOf(id:string){return builtIn[id]||state.catalog.find(a=>a.id===id)?.name||found.find(a=>a.id===id)?.name||id.replace(/^pkg:/,'')}
 function useProfile(p:BoxTemplate){
  if(!target||!opts)return
  if(p.household&&!baselineKey){notify('Load the household baseline before using this profile.');return}
  setApplied(p.name);setDraft(p.name);setFocus(0);setSharedOK(false)
  setPin(p.household?baselineKey:'')
  setLayoutOnly(false)
  setCleanup(!!p.cleanup)
  setRemove(p.reclaim||[])
  setExtras(p.extras||[]);filterApps('')
  setLook(!!p.theme);setTheme(p.theme||opts.defaults)
  setTiles((p.tiles||[]).map(id=>({id,name:p.names?.[id]||nameOf(id)})))
  setVpn(!!p.vpn);setRoute(p.vpn?.route||'home');setLockdown(!!p.vpn?.lockdown)
  setLive(p.live);setPreview(p.preview);setSilo(p.silo);setReboot(p.reboot)
  notify('Profile loaded for review. Nothing sent to the TV.')
 }
 async function saveProfile(remove=false){
  const name=draft.trim()
  if(!name)return
  const exists=profiles.some(p=>p.name.toLowerCase()===name.toLowerCase())
  if((remove||exists)&&!confirm((remove?'Remove':'Replace')+' profile “'+name+'”? This does not change any TV.'))return
  const profile:BoxTemplate={name,live,preview:live&&preview,silo,reboot,cleanup,reclaim,household:!!pin}
  if(look){profile.theme=theme;profile.tiles=tiles.map(t=>t.id);profile.extras=extras;profile.names=Object.fromEntries(tiles.filter(t=>t.name.trim()&&t.name.trim()!==nameOf(t.id)).map(t=>[t.id,t.name.trim()]))}
  if(vpn)profile.vpn={route,lockdown:route==='all'&&lockdown}
  setBusy(true)
  try{
   setProfiles(await api('/api/setup/profiles',{action:remove?'remove':exists?'replace':'create',profile:remove?{name}:profile}))
   if(remove){setDraft('');if(applied===name)setApplied('')}
   notify(remove?'Profile removed':'Profile saved on this Gander server')
  }catch(e){notify((e as Error).message)}finally{setBusy(false)}
 }
 const choices:Tile[]=[...catalog.map(a=>({id:a.id,name:builtIn[a.id]||a.name,label:a.name})),...found].filter(c=>!tiles.some(t=>t.id===c.id))
 const add=(t:Tile)=>{if(tiles.length>=12)return;setExtras(old=>old.filter(id=>id!==t.id));setTiles([...tiles,t]);setFocus(tiles.length);setScreen('home')}
 const matchesApp=(c:Tile)=>[c.id,c.name,c.label].join(' ').toLowerCase().includes(appFilter.toLowerCase().trim())
 const drop=(i:number)=>{setTiles(tiles.filter((_,n)=>n!==i));setFocus(0)}
 const move=(i:number,by:number)=>{const j=i+by;if(j<0||j>=tiles.length)return;const next=[...tiles];[next[i],next[j]]=[next[j],next[i]];setTiles(next);setFocus(j)}
 const rename=(i:number,name:string)=>setTiles(tiles.map((t,n)=>n===i?{...t,name}:t))
 // Silo on the home row follows the Silo switch unless it was placed by hand.
 function toggleSilo(on:boolean){
  setSilo(on)
  if(on)setExtras(old=>old.filter(id=>id!=='silo'))
  setTiles(t=>on&&!t.some(x=>x.id==='silo')&&t.length<12?[...t.slice(0,1),{id:'silo',name:'Silo'},...t.slice(1)]:!on?t.filter(x=>x.id!=='silo'):t)
 }
 async function scan(){
  if(!target)return notify('Pick a box first')
  setBusy(true)
  try{const r=await api('/api/setup/apps',{address:target});setFound((r.apps||[]).map((a:{id:string;name:string;off?:boolean})=>({id:a.id,name:a.name,label:a.off?`${a.name} (switched off, turns back on)`:a.name})));notify(r.apps?.length?`Found ${r.apps.length} more apps on this box`:'No other TV apps on this box')}
  catch(e){notify((e as Error).message)}finally{setBusy(false)}
 }
 const preserve=layoutOnly
 const selectedApp=(id:string)=>look&&(tiles.some(t=>t.id===id)||extras.includes(id))
 const pinQuery={address:target,baseline:pin,home:look,player:(!preserve&&live)||selectedApp('tumbletv'),silo:(!preserve&&silo)||selectedApp('silo'),pair:!preserve&&silo,youTube:selectedApp('electriceel')}
 const fresh=address==='other'
 const pinKey=JSON.stringify({...pinQuery,fresh})
 const inspected=fresh&&pinReport?.key===pinKey?pinReport.inspected:undefined
 useEffect(()=>{setPairCode('');setPairAddress('')},[address])
 useEffect(()=>reportPins(undefined),[pinKey])
 async function checkBuilds(){
  checkBusy(true);reportPins(undefined)
  try{const result=await api('/api/setup/check-builds',{...pinQuery,fresh});reportPins({key:pinKey,...(fresh?result:{lines:result})})}
  catch(e){reportPins({key:pinKey,lines:[(e as Error).message]})}finally{checkBusy(false)}
 }
 const problems:string[]=[]
 if(preserve&&(!pin||!look))problems.push('Restore household builds and Home, or explicitly clear Keep accounts.')
 if(!target)problems.push('Pick a box.')
 if(fresh&&!inspected)problems.push('Inspect the new TV before deploying.')
 if(pin&&pin!==baselineKey)problems.push('Household builds changed. Reload the profile or reselect household builds.')
 if(pin&&!look&&!live)problems.push('Select Home or Live TV, or clear household builds.')
 if(cleanup&&!reference&&!look)problems.push('Select Home for first-time cleanup.')
 if(reclaim&&!look)problems.push('Select Home or use Remove selected apps only.')
 if(!preserve&&(fresh||applied)&&live&&!user.trim()&&!sharedOK)problems.push('Choose a box login or confirm the shared household login.')
 if(look&&!tiles.length)problems.push('Put at least one app on the home row.')
 if(look&&opts&&!opts.themes)problems.push('This Gander install has no theme builder.')
 if(!preserve&&vpn&&opts&&!opts.vpnReady)problems.push('Add the VPN manager under Integrations.')
 if(!preserve&&live&&opts&&!opts.chanmeshReady)problems.push('Switch on ChanMesh sign-in under Integrations.')
 const ready=/^https:\/\/.+/i.test(siloUrl.trim())
 if(!preserve&&silo&&!ready)problems.push('Enter the HTTPS server address for Silo.')
 const anything=look||vpn||live||silo
 async function deploy(onlySilo=false){
  if(fresh&&(!inspected||onlySilo))return notify('Inspect and enroll the TV with a full deployment first.')
  const names:Record<string,string>={}
  tiles.forEach(t=>{if(t.name.trim()&&t.name.trim()!==nameOf(t.id))names[t.id]=t.name.trim()})
  const body:any={address:target,inspected,reboot:!onlySilo&&reboot}
  if(!onlySilo&&pin)body.baseline=pin
  if(!onlySilo&&cleanup)body.cleanup=true
  if(!onlySilo&&reclaim){if(!approveRemoval())return;body.reclaim=reclaim}
  if(!onlySilo&&look){body.theme=theme;body.tiles=tiles.map(t=>t.id);body.extras=extras;if(Object.keys(names).length)body.names=names}
  if(!preserve&&!onlySilo&&vpn)body.vpn={route,lockdown:route==='all'&&lockdown}
  if(!preserve&&!onlySilo&&live)body.chanmesh={user:user.trim(),preview}
  if(!preserve&&silo)body.silo={url:siloUrl.trim()}
  setBusy(true)
  try{await runOp('/api/setup/deploy',body)}finally{setBusy(false)}
 }
 async function revoke(){
  if(!confirm(`Delete the tunnel "${saved?.peerName}" on the VPN manager and remove it from this box? The box loses its way home until you deploy a new tunnel.`))return
  await runOp('/api/setup/revoke',{address:target});void load()
 }
 return <div className="overview setup">
  <header className="ovhead"><div><h1>Box setup</h1><p>Pick the look and the services, then press Deploy. Gander installs what is needed, configures the box and opens Silo pairing last.</p></div><span className="pill"><Rocket size={15}/> One pass</span></header>
  <div className="setupGrid">
   <div>
    <section className="card">
     <h2>Box</h2>
     {!!state.boxes.length&&<HouseholdPlayback boxes={state.boxes} api={api}/>}
     <label>Which box<select disabled={scanning} value={address} onChange={e=>setAddress(e.target.value)}><option value="">Pick a box</option>{state.boxes.map(b=><option key={b.id} value={b.address||b.id}>{b.name||b.id}</option>)}<option value="other">A box that is not in the fleet yet</option></select></label>
     {fresh&&<div className="fleetAudit">
      <h3>Connect a new household TV</h3>
      <p>Finish Android setup on the TV, join this network and enable debugging. For a recipient, use <button className="link" onClick={()=>openTab('family')}>Friends &amp; Family</button> instead.</p>
      <details><summary>Pair with a temporary code</summary>
       <label>Pairing IP and port<input disabled={busy} value={pairAddress} onChange={e=>setPairAddress(e.target.value)}/></label>
       <label>Temporary code<input type="password" autoComplete="off" inputMode="numeric" maxLength={6} value={pairCode} onChange={e=>setPairCode(e.target.value)}/></label>
       <button disabled={busy||!pairAddress||!/^\d{6}$/.test(pairCode)} onClick={pairNew}>Pair only</button>
      </details>
      <label>Connect IP and port<input disabled={checkingPins||busy} value={other} onChange={e=>setOther(e.target.value)} placeholder="Address on the main debugging screen"/></label>
      <small>Approve debugging on the TV. Load a profile, then inspect. Only Deploy adds this TV to your household.</small>
     </div>}
     {saved?.updatedAt&&<p className="muted">Last saved {new Date(saved.updatedAt).toLocaleString()}.</p>}
     {reference&&<PlaybackCheck key={target} address={target} api={api} disabled={busy||scanning||checkingPins}/>}
     {saved?.theme&&<div className="fleetAudit">
      <h3>{saved.review&&!saved.review.homeChecked?'Finish Home verification':'Check saved Home'}</h3>
      <p>Leave QLauncher visible. Compare the saved row, clock, Home route and stock fallback without applying draft changes or restarting.</p>
      {saved.review?.tunnel&&<small>Also checks the VPN interface after startup.</small>}
      <button type="button" disabled={busy||scanning||checkingPins} onClick={verifySaved}>Verify saved Home</button>
      {finish?.target===target&&<div role="status">{finish.lines.map(line=><p className={finish.ok?'':'warnline'} key={line}>{line}</p>)}</div>}
      {saved.review?.silo&&saved.review.homeChecked&&<p>Home verified. Review your server in Silo and choose Apply Silo only.</p>}
     </div>}
     {saved?.siloPending&&saved.siloUrl&&<div className="fleetAudit"><h3>Silo approval not yet verified</h3>
      <p>If you already approved this TV, leave its profile picker open and check sign-in. No need to redeploy.</p>
      <SiloApproval key={target} address={saved.siloUrl} target={target} api={api} confirmed={()=>{notify('Silo profile picker verified');void load()}}/>
     </div>}
     {reference&&<div className="fleetAudit">
      <h3>Household comparison</h3>
      <p className="muted">Read installed versions and the default launcher. Compare saved layouts, not live screen contents. VPN and accounts are excluded.</p>
      <button disabled={scanning||busy||!opts} onClick={compareFleet}>{scanning?'Checking '+(rows.length+1)+' of '+state.boxes.length:'Compare household to '+(reference.name||reference.id)}</button>
      <div aria-live="polite">{rows.map((r,i)=><div className="auditItem" key={i}>
       <b>{r.name}{i===0?' · Reference':''}</b>
       <span>{rows[0]?.report?comparison(r,rows[0].report):r.error}</span>
       {r.report&&<><small>{r.layout} · {r.report.cleanup.length?r.report.cleanup.join(', ')+' enabled':'No factory apps to disable'}</small>
       {r.report.storage? <div className="storageReview">
        <small>{r.report.storage.free>=0?(r.report.storage.free/1024).toFixed(1)+' GiB free · ':''}{r.report.storage.apps.length?r.report.storage.apps.length+' found · '+r.report.storage.writable.length+' in writable storage':'No eligible apps left'}</small>
        {r.report.storage.hold&&<><small className="warnline">{r.report.storage.hold}</small><small>{r.report.storage.apps.map(id=>(removable[id]||id)+(r.report!.storage!.disabled.includes(id)?' (disabled)':'')).join(', ')}</small></>}
        {!r.report.storage.hold&&!!r.report.storage.apps.length&&<details>
         <summary>Review storage{r.chosen.length?' · '+r.chosen.length+' selected':''}</summary>
         <label className="check"><input type="checkbox" disabled={scanning||busy} checked={r.chosen.length===r.report.storage.apps.length} onChange={e=>chooseApps(r,e.target.checked?r.report!.storage!.apps:[])}/>All eligible apps in this room</label>
         {r.report.storage.apps.map(id=><label className="check" key={id}><input type="checkbox" disabled={scanning||busy} checked={r.chosen.includes(id)} onChange={e=>chooseApps(r,e.target.checked?[...r.chosen,id]:r.chosen.filter(p=>p!==id))}/><span>{removable[id]||id}<small>{r.report!.storage!.writable.includes(id)?'Writable app or update':'Factory image stays'}{r.report!.storage!.disabled.includes(id)?' · Disabled':''}</small></span></label>)}
        </details>}
       </div>:<small>Storage inventory unavailable</small>}
       {!!r.report.review.length&&<small>Third-party apps for review: {r.report.review.join(', ')}</small>}
       <details><summary>Version codes</summary>{Object.entries(baselineApps).map(([id,label])=><small key={id}>{label}: {r.report!.versions[id]??'Not enabled'}</small>)}</details></>}
      </div>)}</div>
      {!!chosenRooms.length&&<div className="storageReview">
       <p>Removal erases app data. Saved apps are protected. Leave each TV idle on QLauncher. Offline or changed rooms need a new comparison.</p>
       <button type="button" disabled={busy||scanning} onClick={cleanRooms}>Review removal on {chosenRooms.length} {chosenRooms.length===1?'TV':'TVs'}</button>
      </div>}
     </div>}
     <h3>Deployment profiles</h3>
     <p className="muted">Pick a box, then load a profile to review and adjust it. Accounts, Silo addresses and VPN peers stay with each box.</p>
     <div className="profileShelf">{profiles.map(p=><button type="button" key={p.name} aria-pressed={applied===p.name} disabled={!target||!opts||busy} onClick={()=>useProfile(p)}>
       {p.theme&&<img src={'/slate/'+p.theme.scene+'.jpg'} alt=""/>}
       <span><b>{p.name}</b><small>{[p.theme&&title(p.theme.scene)+' · '+p.tiles?.length+' apps',p.household&&'Household builds',p.vpn&&'VPN',p.live&&'Live TV',p.silo&&'Silo'].filter(Boolean).join(' · ')}</small></span>
     </button>)}</div>
     <div className="buttonrow"><input aria-label="Deployment profile name" maxLength={48} placeholder="Name these settings" value={draft} onChange={e=>setDraft(e.target.value)}/>
      <button type="button" disabled={busy||!draft.trim()||!anything} onClick={()=>saveProfile()}>Save profile</button>
      {profiles.some(p=>p.name===draft.trim())&&<button type="button" className="link danger" disabled={busy} onClick={()=>saveProfile(true)}>Remove</button>}
     </div>
     <small>Saving never deploys. Unchecked services are left alone. For standalone boxes use <button className="link" onClick={()=>openTab('family')}>Friends &amp; Family</button>.</small>
    </section>
    <BaselineCard boxes={state.boxes} revision={state.updatedAt} source={saved?.theme?reference:undefined} api={api} notify={notify} pin={pin} onBaseline={setBaselineKey} onPin={key=>{setPin(key);if(key)setPreview(false)}}/>
    {(fresh||pin||preserve)&&<section className="card"><h2>{fresh?'Before enrollment':'Household build check'}</h2>
     {((look&&pin)||preserve)&&<label className="check"><input type="checkbox" checked={layoutOnly} onChange={e=>setLayoutOnly(e.target.checked)}/>Keep accounts and tunnel unchanged</label>}
     <p>{fresh?'Verify identity, main profile, storage and any selected household builds without installing apps.':'Compare saved files with the selected TV without installing or opening apps.'} Deploy checks again.</p>
     <button type="button" disabled={(!pin&&!fresh)||busy||checkingPins||!target||(!!pin&&!look&&(!live||preserve))} onClick={checkBuilds}>{checkingPins?'Checking TV…':fresh?'Inspect without enrolling':'Check saved builds'}</button>
     {inspected&&<p>Identity verified. Not enrolled yet.</p>}
     <div role="status">{pinReport?.key===pinKey&&pinReport.lines.map(line=><p key={line}>{line}</p>)}</div>
    </section>}
    <section className="card">
     <label className="check head"><input type="checkbox" checked={look} onChange={e=>setLook(e.target.checked)}/><h2>Home screen</h2></label>
     {look&&<>
      <SlateEditor {...{theme,setTheme,tiles,focus,setFocus,screen,setScreen}} scenes={opts?.scenes||[theme.scene]}/>
      <h3>Home row</h3>
      <p className="muted">Left to right, as it appears on the TV. Select an app to rename or move it.</p>
      {tiles[focus]&&<div className="tileEdit"><input aria-label="Name on the home row" maxLength={24} value={tiles[focus].name} onChange={e=>rename(focus,e.target.value)}/><button type="button" aria-label="Move left" disabled={focus===0} onClick={()=>move(focus,-1)}><ArrowLeft size={16}/></button><button type="button" aria-label="Move right" disabled={focus===tiles.length-1} onClick={()=>move(focus,1)}><ArrowRight size={16}/></button><button type="button" aria-label="Take off the home row" onClick={()=>drop(focus)}><X size={16}/></button></div>}
      <label>App library · {tiles.length}/12 on Home<input type="search" placeholder="Search installed and catalog apps" value={appFilter} onChange={e=>filterApps(e.target.value)}/></label>
      <div className="tileChoices">{choices.filter(matchesApp).map(c=><button type="button" disabled={tiles.length>=12} key={c.id} onClick={()=>add({id:c.id,name:c.name})}>+ {c.label||c.name}</button>)}<button type="button" className="ghost" disabled={busy||!target} onClick={scan}><Search size={15}/> Find apps already on this box</button></div>
      <details className="optionalApps"><summary>Install without a Home tile · {extras.length} selected</summary>
       <p className="muted">Optional catalog apps only. Removing a selection does not uninstall an app. Adding its Home tile moves it out of this list.</p>
       {choices.filter(c=>!c.id.startsWith('pkg:')&&c.id!=='tumbletv'&&!(silo&&c.id==='silo')&&(matchesApp(c)||extras.includes(c.id))).map(c=><label key={c.id} className="check"><input type="checkbox" checked={extras.includes(c.id)} disabled={!extras.includes(c.id)&&extras.length>=12} onChange={e=>setExtras(e.target.checked?[...extras,c.id]:extras.filter(id=>id!==c.id))}/>{c.label||c.name}</label>)}
      </details>
     </>}
    </section>
   </div>
   <div>
    {preserve?<section className="card"><h2>Accounts and tunnel preserved</h2><p>Deploy installs missing Home apps and applies your scene. No Live TV sign-in, Silo pairing or VPN changes. Cleanup and restart follow your choices.</p></section>:<>
    <section className="card">
     <label className="check head"><input type="checkbox" checked={vpn} onChange={e=>setVpn(e.target.checked)}/><h2><ShieldCheck size={17}/> Home tunnel</h2></label>
     <p className="muted">A WireGuard tunnel that is always on, so the box reaches home from any network. Gander creates the box's own peer on your VPN manager.</p>
     {vpn&&<>
      {opts&&!opts.vpnReady&&<p className="warnline">The VPN manager is not connected yet. <button type="button" className="link" onClick={()=>openTab('integrations')}>Add it under Integrations</button></p>}
      <label className="check"><input type="radio" name="route" checked={route==='home'} onChange={()=>{setRoute('home');setLockdown(false)}}/><span>Home services only<small>Live TV and private home addresses use the tunnel. Netflix and the rest use the local network at full speed.</small></span></label>
      <label className="check"><input type="radio" name="route" checked={route==='all'} onChange={()=>setRoute('all')}/><span>Everything through home<small>All traffic leaves from your home connection. Slower, and uses your home upload.</small></span></label>
      {route==='all'&&<label className="check"><input type="checkbox" checked={lockdown} onChange={e=>setLockdown(e.target.checked)}/><span>Block traffic when the tunnel is down<small>Only applied once Gander has seen the tunnel connect.</small></span></label>}
      {saved?.peerName&&<p className="muted">This box already has the peer "{saved.peerName}". Deploy reuses it. <button type="button" className="link danger" onClick={revoke}>Revoke it</button></p>}
     </>}
    </section>
    <section className="card">
     <label className="check head"><input type="checkbox" checked={live} onChange={e=>setLive(e.target.checked)}/><h2><Tv size={17}/> Live TV from ChanMesh</h2></label>
     <p className="muted">Installs TumbleTV and signs it in to your ChanMesh server. The box only ever talks to ChanMesh.</p>
     {live&&<>
      {opts&&!opts.chanmeshReady&&<p className="warnline">ChanMesh sign-in is off. <button type="button" className="link" onClick={()=>openTab('integrations')}>Set it up under Integrations</button></p>}
      <label>Login for this box<input value={user} onChange={e=>setUser(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g,'-'))} placeholder="blank uses the shared household login"/><small>A login of its own lets you limit or switch off just this box in ChanMesh.</small></label>
      {(fresh||applied)&&!user.trim()&&<label className="check"><input type="checkbox" checked={sharedOK} onChange={e=>setSharedOK(e.target.checked)}/>Use the household login on this box</label>}
      {pin?<small>Household TumbleTV build selected. Preview updates are off.</small>:<label className="check"><input type="checkbox" checked={preview} onChange={e=>setPreview(e.target.checked)}/><span>Use the newest preview build<small>Includes scene art, matching navigation and clock placement. Older versions may only match colours.</small></span></label>}
      {look&&saved&&<><button type="button" disabled={busy||!target} onClick={()=>runOp('/api/setup/deploy',{address:target,playerOnly:{theme,preview}})}>{preview?'Update preview & match scene':'Match player scene only'}</button>
      <small>Existing TumbleTV installs only. Leaves sign-in, launcher, VPN and Silo untouched. No restart.</small></>}
     </>}
    </section>
    <section className="card">
     <label className="check head"><input type="checkbox" checked={silo} onChange={e=>toggleSilo(e.target.checked)}/><h2><Film size={17}/> Silo</h2></label>
     <p className="muted">Gander sets the server address. Approve the box in Silo from this computer or scan the TV code with your phone. Only Silo handles your login.</p>
     {silo&&<>
      <label>HTTPS server address<input value={siloUrl} onChange={e=>setSiloUrl(e.target.value)} placeholder="https://silo.example.com" inputMode="url" autoComplete="off"/></label>
      {ready&&!(saved?.siloPending&&saved.siloUrl===siloUrl.trim())&&<SiloApproval key={target+siloUrl} address={siloUrl.trim()} target={saved?.siloUrl===siloUrl.trim()?target:undefined} api={api}/>}
      <p className="muted">For an account change, sign out in Silo on the TV first. Pairing opens after any requested restart.</p>
      {!fresh&&<button type="button" disabled={!opts||busy||!target||!ready} onClick={()=>deploy(true)}>Apply Silo only</button>}
      <small>Leaves the home row, tunnel and Live TV alone. No restart.</small>
     </>}
    </section>
    </>}
    <section className="card deployCard">
     <h2>Deploy</h2>
     <label className="check"><input type="checkbox" checked={cleanup} onChange={e=>{setCleanup(e.target.checked);setRemove([])}}/><span>Include factory cleanup<small>Requires an idle TV with managed Home. Apps in your layout or install list are protected.</small></span></label>
     {cleanup&&<>
      <label className="check"><input type="checkbox" checked={!!reclaim} onChange={e=>setRemove(e.target.checked?Object.keys(removable):[])}/><span>Remove apps to free space<small>{reclaim?'Erases app data. Saves writable installers locally and removes updates. Factory originals stay on the system image.':'Off: only disable factory YouTube, YouTube Music, Play Games, Netflix and its helper.'}</small></span></label>
      {reclaim&&<fieldset><legend>Remove if installed</legend>{Object.entries(removable).map(([id,label])=><label className="check" key={id}><input type="checkbox" checked={remove.includes(id)} onChange={e=>setRemove(e.target.checked?[...remove,id]:remove.filter(p=>p!==id))}/>{label}</label>)}
      {reference&&<button type="button" disabled={busy||scanning||!target} onClick={()=>{if(approveRemoval())void runOp('/api/setup/deploy',{address:target,cleanup:true,reclaim,tiles:[...tiles.map(t=>t.id),...extras]})}}>Remove selected apps only</button>}</fieldset>}
     </>}
     {!reclaim&&reference&&rows[0]?.report&&<button disabled={busy||scanning} onClick={()=>{
      if(rows[0].report!.cleanup.length&&!confirm('Disable these factory apps on '+rows[0].name+' if still eligible? '+rows[0].report!.cleanup.join(', ')))return
      void runOp('/api/setup/deploy',{address:target,cleanup:true,reviewed:rows[0].report!.cleanup,tiles:tiles.map(t=>t.id),reboot:false})
     }}>{rows[0].report.cleanup.length?'Apply factory cleanup only':'Verify factory cleanup'}</button>}
     {applied&&<p className="muted">Starting from {applied}. Changes apply only to the selected TV.</p>}
     <ul className="plan">
      {pin&&<li>Approved household builds · no replacements</li>}
      {look&&<li>Home screen: {title(theme.scene)}, {tiles.length} app{tiles.length===1?'':'s'}</li>}
      {look&&extras.length>0&&<li>Install only: {extras.map(nameOf).join(', ')}</li>}
      {cleanup&&<li>{reclaim?'Remove eligible apps and data: '+remove.map(id=>removable[id]).join(', '):'Disable eligible factory extras'}</li>}
      {preserve&&<li>Keep accounts and tunnel unchanged</li>}
      {!preserve&&vpn&&<li>Tunnel: {route==='home'?'home services only':'everything through home'}{route==='all'&&lockdown?', blocked when down':''}</li>}
      {!preserve&&live&&<li>Live TV: {user.trim()||'shared login'}</li>}
      {!preserve&&silo&&<li>Silo: approve in your browser after setup</li>}
      {!anything&&<li>Nothing picked yet</li>}
     </ul>
     <label className="check"><input type="checkbox" checked={reboot} onChange={e=>setReboot(e.target.checked)}/> Restart the box when finished</label>
     {problems.map(p=><p className="warnline" key={p}>{p}</p>)}
     <button className="primary wide" disabled={!opts||busy||!anything||problems.length>0} onClick={()=>deploy()}><Rocket size={17}/> Deploy to {state.boxes.find(b=>(b.address||b.id)===target)?.name||target||'box'}</button>
     <p className="muted">Takes a few minutes. Keep the TV on; you will see Gander working on the screen.</p>
    </section>
   </div>
  </div>
 </div>
}
