import {useEffect,useState} from 'react'
import {Radio,Plane,Users} from 'lucide-react'

const modes:Record<string,string>={skip:'Do not install',own:'Recipient signs in',dedicated:'Separate managed account',household:'Household account'}
const blank={Label:'',Profile:'guest',Loaner:false,Lineup:'Standard',Streams:1,Silo:'skip',Until:'',Revision:0}
type Plan=typeof blank
export default function Remote({api,preview}:{preview:(silo:boolean)=>void;api:(path:string,body?:any)=>Promise<any>}){
 const [rows,setRows]=useState<Plan[]>()
 const [p,set]=useState(blank)
 const [busy,wait]=useState(false)
 const [msg,note]=useState('')
 useEffect(()=>{api('/api/remote/plans').then(setRows).catch(e=>note(e.message))},[api])
 function change(patch:Partial<Plan>){set({...p,...patch});note('')}
 async function save(remove=false){
  if(remove&&!confirm('Remove this plan only? This does not revoke any active accounts.'))return
  wait(true)
  try{setRows(await api('/api/remote/plans',{Plan:{...p,Loaner:p.Profile==='guest'&&p.Loaner},Remove:remove}));note(remove?'Plan removed.':'Plan saved. No access changes made.');set(blank)}
  catch(e){note((e as Error).message)}finally{wait(false)}
 }
 return <div className="overview">
 <header className="ovhead"><div><h1>Remote Boxes</h1><p>Plan a travel TV or a gift without enrolling it in the household fleet.</p></div><span className="pill"><Radio size={15}/> Planning only</span></header>
 <p>These records do not create accounts, pair devices, install apps or enforce limits. Configure access separately before handoff.</p>
 <div className="grid two"><section className="card"><h2>{p.Revision?'Edit plan':'New access plan'}</h2>
 <form onSubmit={e=>{e.preventDefault();void save()}}>
 <fieldset disabled={busy||!rows} style={{border:0,padding:0,minWidth:0}}>
 <div className="buttonrow">{['guest','travel'].map(v=><button type="button" key={v} className={p.Profile===v?'primary':''} aria-pressed={p.Profile===v} onClick={()=>change({Profile:v,Silo:v==='guest'&&p.Silo==='household'?'skip':p.Silo})}>{v==='guest'?<><Users size={16}/> Managed Guest</>:<><Plane size={16}/> Travel</>}</button>)}</div>
 <label>Box nickname<input required maxLength={40} readOnly={!!p.Revision} placeholder="Guest Box 01" value={p.Label} onChange={e=>change({Label:e.target.value})}/></label>
 {p.Profile==='guest'&&<label>Device ownership<select value={p.Loaner?'loan':'gift'} onChange={e=>change({Loaner:e.target.value==='loan'})}><option value="gift">Gift · recipient owns the box</option><option value="loan">Loan · I retain ownership</option></select></label>}
 <p>{p.Profile==='guest'&&!p.Loaner?'Control your services only. Device management requires separate recipient enrollment.':'Plan device management separately with the user’s agreement.'} VPN access is for authorized media services only, not the full LAN.</p>
 <p>{p.Profile==='guest'?'Use a unique ChanMesh account and VPN peer for this box. Never share the household login.':'Plan a separate VPN peer for this personal box.'}</p>
 <label>ChanMesh lineup name<input required maxLength={40} value={p.Lineup} onChange={e=>change({Lineup:e.target.value})}/></label>
 <label>Simultaneous streams<input type="number" min={1} max={32} required value={p.Streams||''} onChange={e=>change({Streams:Number(e.target.value)})}/></label>
 <label>Planned end date · optional<input type="date" value={p.Until} onChange={e=>change({Until:e.target.value})}/></label>
 <label>Silo · optional<select value={p.Silo} onChange={e=>change({Silo:e.target.value})}>{Object.entries(modes).filter(([k])=>k!=='household'||p.Profile==='travel').map(([k,v])=><option value={k} key={k}>{v}</option>)}</select></label>
 <p>{p.Silo==='skip'?'Leave Silo out of the app selection. Existing installs are not removed.':p.Silo==='own'?'Select Silo during setup. The recipient signs in on the TV. Their library is outside your ChanMesh controls.':'Select Silo during setup and sign in on the TV. Set library permissions in Silo separately.'}</p>
 <div className="buttonrow"><button className="primary" type="submit">Save plan</button>{!!p.Revision&&<><button type="button" onClick={()=>set(blank)}>Cancel</button><button className="danger" type="button" onClick={()=>save(true)}>Remove plan</button></>}</div>
 </fieldset></form>{msg&&<p role="status">{msg}</p>}</section>
 <section className="card"><h2>Saved plans · {rows?.length??0}</h2>
 {rows?.length===0&&<p>No boxes planned yet. Save a plan to keep its choices on this server.</p>}
 {rows?.map(row=><article key={row.Label} style={{borderTop:'1px solid var(--line)',padding:'16px 0'}}><div className="buttonrow"><strong>{row.Label}</strong><span className="pill">{row.Profile==='guest'?'Managed Guest':'Travel'}</span><button disabled={busy} onClick={()=>{set(row);note('')}}>Edit</button><button disabled={busy} onClick={()=>preview(row.Silo!=='skip')}>Preview Home</button></div>
 <p>{row.Lineup} · {row.Streams} {row.Streams===1?'stream':'streams'} · {row.Until||'No end date'}</p><small>{row.Profile==='travel'?'Personal':row.Loaner?'Loan':'Gift'} · Silo: {modes[row.Silo]}</small></article>)}</section></div></div>
}
