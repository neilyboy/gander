import Remote from './Remote'
import Setup,{SiloApproval} from './Setup'
import Workspace,{meshOrigin} from './Workspace'
import Studio,{Design} from './Studio'
import Launcher from './Launcher'
import {Palette,Rocket} from 'lucide-react'
import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Monitor, Send, Package, Boxes, Folder, Cable, History, ShieldCheck, Bird, UploadCloud, Sun, Moon, LogOut } from 'lucide-react';
import {LayoutDashboard,CalendarClock,RefreshCw,ChevronRight,Radio,Activity,Search,SlidersHorizontal,CheckCircle2,TriangleAlert,Clock3,Info} from 'lucide-react';

type AuthState = { hasPassword: boolean; signedIn: boolean; canSetup: boolean };
type BoxRecord = {
  id: string; address: string; name?: string; group?: string; notes?: string; model?: string; maker?: string;
  android?: string; sdk?: string; serial?: string; abi?: string; family?: string; desiredApps?: string[]; chanmeshUser?: string; addedAt?: number; lastSeen?: number;
};
type CatalogApp = {
  homeTile?:boolean;
  id: string; name: string; kind: string; repo?: string; directUrl?: string; packageName?: string; assetMatch?: string;
  license?: string; homepage?: string; notes?: string; enabled: boolean; defaultInstall?: boolean; dependsOn?: string[]; prerelease?: boolean;
  replaceMismatch?: boolean; configProtocol?: string; configActivity?: string; setupAutomation?: string;
};
type ConfigAdapter = {
  id: string; name: string; appId: string; enabled: boolean; extensions: string[]; searchDirs: string[];
  captureDir?: string; remoteDir?: string; packageMatch?: string; importActivity?: string; automation?: string;
};
type CatalogStatus = CatalogApp & { version?: string; asset?: string; url?: string; error?: string };
type AppState = { updatedAt?:number; boxes: BoxRecord[]; catalog: CatalogApp[]; desiredApps?: string[]; chanmesh?: ChanMeshSettings; configAdapters?: ConfigAdapter[] };
type ChanMeshSettings = { url?: string; username?: string; password?: string; sharedDeviceName?: string; autoSync?: boolean };
type FleetDetails = {
  playerBuild?:number; freeMiB?:number;
  ip: string; name?: string; online: boolean; error?: string; model?: string; maker?: string; android?: string; foreground?: string;
  wifiSignal?: string; storage?:string; ipAddress?: string; internetReachable?: boolean; group?: string; abi?: string; checkedAt?: number;
};
type Operation = { id: string; kind: string; status: string; error?: string; createdAt: number; finishedAt?: number; logs: string[] };
type BloatPkg = { package: string; label: string; kind?: string };
type ConfigArtifact = { app: string; name: string; size: number; modified: string };
type Discovered = { name: string; service: string; address: string; ip: string; port: string };

async function api<T = any>(path: string, body?: any): Promise<T> {
  const r = await fetch(path, body === undefined ? {} : {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
  });
  if(r.headers.get('X-Gander-Preview')==='1')document.documentElement.dataset.preview='true'
  const ct = r.headers.get('content-type') || '';
  const data = ct.includes('json') ? await r.json() : await r.text();
  if (!r.ok) throw new Error((data as any)?.error || String(data));
  return data as T;
}

async function apiForm<T = any>(path: string, form: FormData): Promise<T> {
  const r = await fetch(path, { method: 'POST', body: form });
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || 'request failed');
  return data as T;
}

function fmtTime(ms?: number) { return ms ? new Date(ms).toLocaleString() : 'never'; }
function fmtSize(n: number) {
  if (n > 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n > 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${n} B`;
}
function cx(...parts: Array<string | false | undefined>) { return parts.filter(Boolean).join(' '); }

const tabs = [
  ['overview','Overview'],
  ['home','QLauncher Home'],
  ['setup','Box setup'],
  ['remote','Remote Boxes'],
  ['family','Friends & Family'],
  ['fleet', 'TV controls'], ['deploy','Deploy'], ['plans','Fleet plans'], ['provision', 'Provision'], ['catalog', 'Apps'], ['configs', 'Configs'], ['integrations', 'Integrations'], ['operations', 'Operations'], ['security', 'Security']
] as const;
const icons = [LayoutDashboard,Palette,Rocket,Radio,ShieldCheck,Monitor,Send,CalendarClock,Boxes,Package,Folder,Cable,History,ShieldCheck];
type Tab = typeof tabs[number][0];
const navGroups:Array<[string,Tab[]]>=[
  ['',['overview']],
  ['Set up a TV',['setup','home','family','remote']],
  ['Manage TVs',['fleet','catalog','configs','provision']],
  ['Updates',['deploy','plans','operations']],
  ['System',['integrations','security']],
]
const tabFromURL=():Tab=>tabs.find(([key])=>key===location.hash.slice(1).split('/')[0])?.[0]||'overview'
const planPages:Record<string,string>={'#plans/history':'History','#plans/sync':'TV sync','#plans/library':'APK library','#plans/profiles':'Profiles'}

export default function App() {
  const [design,designForFamily]=useState<Design>()
  const [repair,prepare]=useState<{id:string;apps:string[]}>()
  const [light,toggle]=useState(()=>{try{return localStorage.getItem('gander-theme')==='light'}catch{return false}});
  useEffect(()=>{document.documentElement.dataset.theme=light?'light':'dark';try{localStorage.setItem('gander-theme',light?'light':'dark')}catch{}},[light]);
  const [auth, setAuth] = useState<AuthState | null>(null);
  const [authError, setAuthError] = useState('');
  const [tab, selectTab] = useState<Tab>(tabFromURL);
  const [remotePreview,previewRemote]=useState<boolean>()
  const [legacyHome,showLegacy]=useState(false)
  useEffect(()=>{if(tab!=='home')showLegacy(false)},[tab])
  useEffect(()=>{if(tab!=='home')previewRemote(undefined)},[tab])
  useEffect(()=>{if(tab!=='family')designForFamily(undefined);if(tab!=='deploy')prepare(undefined)},[tab])
  function setTab(next:Tab){location.hash=next;selectTab(next)}
  useEffect(()=>{const sync=()=>selectTab(tabFromURL());window.addEventListener('hashchange',sync);return()=>window.removeEventListener('hashchange',sync)},[])
  useEffect(()=>{document.title=auth?.signedIn?(tabs.find(([id])=>id===tab)?.[1]||'Overview')+' · Gander':'Gander'},[tab,auth?.signedIn])
  const [targets,target]=useState<string[]>([])
  const [state, setState] = useState<AppState>({ boxes: [], catalog: [] });
  const [details, setDetails] = useState<Record<string, FleetDetails>>({});
  const [selected, setSelected] = useState('');
  const [operations, setOperations] = useState<Operation[]>([]);
  const [siloJobs,setSiloJobs]=useState<Record<string,{address:string;target:string}>>({})
  useEffect(()=>{if(!auth?.signedIn)setSiloJobs({})},[auth?.signedIn])
  const [toast, setToast] = useState('');

  const loadAuth = useCallback(async () => {
    try { setAuth(await api<AuthState>('/api/auth')); } catch (e) { setAuthError((e as Error).message); }
  }, []);
  const loadState = useCallback(async () => {
    try {
      const s = await api<AppState>('/api/state');
      setState(s);
      if (!s.boxes.some(b => b.id === selected)) setSelected(s.boxes[0]?.id || '');
    } catch { /* signed out or offline */ }
  }, [selected]);
  const loadOperations = useCallback(async () => {
    try { setOperations(await api<Operation[]>('/api/operations')); } catch { }
  }, []);

  useEffect(() => { loadAuth(); }, [loadAuth]);
  useEffect(() => { if (auth && !auth.signedIn){target([])} }, [auth]);
  useEffect(() => { window.scrollTo(0, 0); target([]) }, [tab]);
  useEffect(() => { if (auth?.signedIn) { loadState(); loadOperations(); } }, [auth?.signedIn, loadState, loadOperations]);
  // Show the last saved TV check right away; it never contacts a TV.
  useEffect(() => { if (!auth?.signedIn) return; api<{ boxes: FleetDetails[] }>('/api/boxes/details?cached=1').then(r => setDetails(prev => Object.keys(prev).length ? prev : Object.fromEntries(r.boxes.map(b => [b.ip, b])))).catch(() => {}); }, [auth?.signedIn]);
  useEffect(() => {
    if (!auth?.signedIn) return;
    const t = setInterval(()=>{if(!document.hidden)loadOperations()}, operations.some(o=>o.status==='running')?2200:15000);
    return () => clearInterval(t);
  }, [auth?.signedIn, loadOperations, operations.some(o=>o.status==='running')]);

  async function refreshFleet() {
    const r = await api<{ boxes: FleetDetails[] }>('/api/boxes/details');
    const map: Record<string, FleetDetails> = {};
    r.boxes.forEach(b => { map[b.ip] = b; });
    setDetails(map);
  }
  function notify(msg: string) { setToast(msg); setTimeout(() => setToast(''), 3600); }
  async function runOp(path: string, body: any, after?: () => void) {
    try {
      const op = await api<Operation>(path, body);
      if(path==='/api/setup/deploy'&&body.silo?.url)setSiloJobs(old=>({...old,[op.id]:{address:body.silo.url,target:body.address}}))
      setOperations(prev => [op, ...prev.filter(x => x.id !== op.id)]);
      if (op.kind !== 'remote-control') setTab('operations');
      const timer = setInterval(async () => {
        try {
          const cur = await api<Operation>('/api/operation?id=' + encodeURIComponent(op.id));
          setOperations(prev => [cur, ...prev.filter(x => x.id !== cur.id)]);
          if (cur.status !== 'running') {
            clearInterval(timer);
            loadState();
            after?.();
            if (after && cur.status==='failed') notify('Remote command failed. See Operations.');
            if (!after) notify(`Operation ${cur.kind} ${cur.status}`);
          }
        } catch { clearInterval(timer); }
      }, 900);
    } catch (e) { notify((e as Error).message); }
  }

  if (!auth) return <div className="boot"><div className="brandmark">Gander</div><p>{authError || 'Loading…'}</p></div>;
  if (!auth.signedIn) return <Login auth={auth} onDone={() => { setAuthError(''); loadAuth(); }} />;

  const selectedBox = state.boxes.find(b => b.id === selected);
  return <div className="shell">
    <aside className="sidebar">
      <div className="brandmark"><Bird className="goose" size={32}/> Gander</div>
      <div className="tagline">Rooms &amp; TV controls</div>
      <Workspace page="Gander" server={state.chanmesh?.url}/>
      <nav aria-label="Gander pages">{navGroups.map(([heading,keys])=><div className="navgroup" key={heading||'top'} role="group" aria-label={heading||'Overview'}>
        {heading&&<span className="navlabel">{heading}</span>}
        {keys.map(id=>{const i=tabs.findIndex(([key])=>key===id),Icon=icons[i];return <button key={id} className={cx('navitem', tab === id && 'active')} aria-current={tab===id?'page':undefined} onClick={() => setTab(id)}><Icon size={17}/>{tabs[i][1]}{id==='operations'&&operations.some(o=>o.status==='running')&&<span className="pill">Live</span>}</button>})}
      </div>)}</nav>
      <button className="ghost theme" onClick={()=>toggle(!light)}>{light?<Moon size={16}/>:<Sun size={16}/>}{light?'Dark':'Light'} mode</button>
      <div className="sidefooter">
        <span>{state.boxes.length} box{state.boxes.length === 1 ? '' : 'es'}</span>
        <button className="link" onClick={async () => { await api('/api/auth/logout', {}); setState({boxes:[],catalog:[]});setDetails({});setOperations([]);loadAuth(); }}><LogOut size={15}/>Sign out</button>
      </div>
    </aside>
    <main>
      <div className="warning sandbox">Isolated preview · Plans are saved here only. No TV actions, external checks or scheduled jobs will run.</div>
      {tab==='fleet'&&<div className="quick"><button className="primary" onClick={()=>setTab('deploy')}><Send size={16}/>New deployment</button></div>}
      {tab==='overview'&&<Overview state={state} details={details} refreshFleet={refreshFleet} reload={loadState} open={(dest,ids)=>{target(ids);if(ids.length)setSelected(ids[0]);setTab(dest)}}/>}
      {tab==='home'&&!legacyHome&&remotePreview===undefined&&<Launcher catalog={state.catalog} api={api} runOp={runOp} setup={()=>setTab('setup')} legacy={()=>showLegacy(true)}/>}
      {tab==='home'&&legacyHome&&<button onClick={()=>showLegacy(false)}>Back to QLauncher Home</button>}
      {tab==='home'&&(legacyHome||remotePreview!==undefined)&&<Studio remote={remotePreview} exit={()=>previewRemote(undefined)} key={String(remotePreview)} catalog={state.catalog} boxes={state.boxes} api={api} family={d=>{designForFamily(d);setTab('family')}} repair={(id,apps)=>{prepare({id,apps});setTab('deploy')}}/>}
      {tab==='deploy'&&<Deploy initial={repair?[repair.id]:targets} missing={repair?.apps} state={state} selected={selected} runOp={runOp} notify={notify}/>}
      {tab==='setup'&&<Setup state={state} selected={selected} api={api} runOp={runOp} notify={notify} openTab={t=>setTab(t as Tab)}/>}
      {tab==='remote'&&<Remote preview={silo=>{previewRemote(silo);setTab('home')}} api={api}/>}
      {tab==='family'&&<FamilySetup state={state} runOp={runOp} design={design}/>}
      {tab==='plans'&&<Plans initial={targets} state={state} selected={selected} notify={notify}/>}
      {toast && <div className="toast">{toast}</div>}
      {tab === 'fleet' && <FleetPage state={state} details={details} selected={selected} setSelected={setSelected} refreshFleet={refreshFleet} runOp={runOp} loadState={loadState} notify={notify} />}
      {tab === 'provision' && <ProvisionPage state={state} selected={selected} setSelected={setSelected} runOp={runOp} />}
      {tab === 'catalog' && <CatalogPage state={state} selected={selected} runOp={runOp} loadState={loadState} notify={notify} />}
      {tab === 'configs' && <ConfigsPage state={state} selected={selected} runOp={runOp} notify={notify} />}
      {tab === 'integrations' && <IntegrationsPage state={state} loadState={loadState} notify={notify} />}
      {tab === 'operations' && <OperationsPage operations={operations} siloJobs={siloJobs} />}
      {tab === 'security' && <SecurityPage notify={notify} />}
      {selectedBox && ['fleet','catalog','configs','provision'].includes(tab) && <div className="selectedbar">Selected box: <b>{selectedBox.name || selectedBox.model || selectedBox.id}</b><span>{selectedBox.id}</span></div>}
    </main>
  </div>;
}

function Login({ auth, onDone }: { auth: AuthState; onDone: () => void }) {
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const setup = !auth.hasPassword;
  async function submit(e: FormEvent) {
    e.preventDefault();
    setError('');
    try {
      await api(setup ? '/api/auth/setup' : '/api/auth/login', { password });
      onDone();
    } catch (e) { setError((e as Error).message); }
  }
  return <div className="loginpage">
    <form className="logincard" onSubmit={submit}>
      <div className="brandmark large"><Bird className="goose" size={38}/> Gander</div>
      <p>{setup ? 'Choose the password for this self-hosted console.' : 'Sign in to manage your Android TV fleet.'}</p>
      {setup && !auth.canSetup && <div className="warning">Open Gander directly from the home network to perform first-time setup.</div>}
      <input autoFocus type="password" value={password} onChange={e => setPassword(e.target.value)} placeholder={setup ? 'New password (8+ characters)' : 'Password'} />
      {error && <div className="error">{error}</div>}
      <button className="primary" disabled={setup && !auth.canSetup}>{setup ? 'Create password' : 'Sign in'}</button>
      <small>Local-first. No cloud account. No telemetry.</small>
    </form>
  </div>;
}

function FleetPage({ state, details, selected, setSelected, refreshFleet, runOp, loadState, notify }: {
  state: AppState; details: Record<string, FleetDetails>; selected: string; setSelected: (s: string) => void;
  refreshFleet: () => Promise<void>; runOp: (path: string, body: any, after?: () => void) => Promise<void>; loadState: () => Promise<void>; notify: (s: string) => void;
}) {
  const [checking, setChecking] = useState(false);
  const [shotTick, setShotTick] = useState(0);
  const [discovered, setDiscovered] = useState<Discovered[]>([]);
  const [scanning, setScanning] = useState(false);
  const [pairAddr, setPairAddr] = useState('');
  const [pairCode, setPairCode] = useState('');
  const [pairingNow,setPairingNow]=useState(false)
  const [connectAddr, setConnectAddr] = useState('');
  const [restore,setRestore]=useState('')
  const [launchPkg, setLaunchPkg] = useState('');
  const [textValue, setTextValue] = useState('');
  const groups = useMemo(() => {
    const m = new Map<string, BoxRecord[]>();
    state.boxes.forEach(b => {
      const g = b.group || 'Ungrouped';
      m.set(g, [...(m.get(g) || []), b]);
    });
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [state.boxes]);
  const onlineCount = Object.values(details).filter(b => b.online).length;

  async function check() {
    setChecking(true);
    try { await refreshFleet(); setShotTick(Date.now()); } catch (e) { notify((e as Error).message); } finally { setChecking(false); }
  }
  async function discover() {
    setScanning(true);
    try {
      const found = await api<Discovered[]>('/api/adb/discovered');
      setDiscovered(found);
      notify(found.length ? `mDNS scan found ${found.length} device${found.length === 1 ? '' : 's'}` : 'mDNS scan complete: no wireless debugging devices found');
    } catch (e) { notify((e as Error).message); } finally { setScanning(false); }
  }
  async function pair() {
    setPairingNow(true)
    try {
      await api('/api/boxes/pair', { pair: pairAddr, code: pairCode });
      notify('Paired. Now connect using the wireless debugging address.');
    } catch (e) { notify((e as Error).message); } finally {setPairCode('');setPairingNow(false)}
  }
  async function updateBox(box: BoxRecord, patch: Partial<BoxRecord>) {
    const { chanmeshUser: _chanmeshUser, ...editable } = box;
    await api('/api/boxes/update', { ...editable, ...patch });
    await loadState();
  }
  const selDetail = details[selected];
  return <>
    <section className="hero">
      <div>
        <h1>TV controls</h1>
        <p>Select a TV to control it on its own, or start a deployment across rooms.</p>
      </div>
      <div className="stats">
        <div><b>{state.boxes.length}</b><span>boxes</span></div>
        <div><b>{Object.keys(details).length ? onlineCount : '–'}</b><span>online</span></div>
        <div><b>{groups.length}</b><span>groups</span></div>
      </div>
    </section>

    <section className="grid two">
      <div className="card">
        <div className="cardhead"><h2>Boxes</h2><button onClick={check} disabled={checking}>{checking ? 'Checking…' : 'Deep scan'}</button></div>
        {!state.boxes.length && <p className="muted">No boxes yet. Pair or connect one below.</p>}
        {groups.map(([group, boxes]) => <div key={group}>
          <div className="grouplabel">{group}</div>
          {boxes.map(box => {
            const d = details[box.id]||details[box.address];
            return <div className={cx('boxrow', selected === box.id && 'selected')} key={box.id} onClick={() => setSelected(box.id)}>
              <button className="screenicon" aria-label={'Select '+(box.name||box.id)}><Monitor size={25}/></button>
              <div className="boxmeta">
                <b>{box.name || d?.name || box.model || box.id}</b>
                <small>{[box.model,box.android&&'Android '+box.android,box.abi].filter(Boolean).join(' · ')}</small>
                <small>{box.id}</small>
                <div className="pills">
                  {d?.online ? <span className="pill ok">online</span> : d?.error ? <span className="pill bad">offline</span> : <span className="pill">not scanned</span>}
                  {d?.foreground && <span className="pill">{d.foreground}</span>}
                  {d?.wifiSignal && <span className="pill">Wi-Fi {d.wifiSignal}</span>}
                  {d?.storage&&<span className={cx('pill',d.freeMiB!=null&&d.freeMiB>=0&&d.freeMiB<1024&&'low')} title={d.freeMiB!=null&&d.freeMiB>=0&&d.freeMiB<1024?'Running low. Under 1 GiB free can block app updates.':undefined}>{d.storage}</span>}
                  {!!d?.playerBuild&&<span className="pill">TumbleTV {d.playerBuild}</span>}
                </div>
                <input aria-label="Group" className="groupinput" defaultValue={box.group || ''} placeholder="Add group" onClick={e => e.stopPropagation()} onBlur={e => {if(e.target.value.trim()!==(box.group||''))updateBox(box, { group: e.target.value.trim() }).catch(e=>notify(e.message))}} />
              </div>
              <div className="rowactions" onClick={e => e.stopPropagation()}>
                <button onClick={() => runOp('/api/boxes/inspect', { box: box.id }, check)}>Inspect</button>
                <button className="danger ghost" onClick={async () => { if (confirm('Forget this box?')) { await api('/api/boxes/forget', { box: box.id }); await loadState(); } }}>Forget</button>
              </div>
            </div>;
          })}
        </div>)}
      </div>

      <div className="card">
        <h2>Add or reconnect a box</h2>
        <label>Connection type<select value={restore} onChange={e=>{setRestore(e.target.value);setConnectAddr('');setPairCode('');setPairAddr('')}}>
         <option value="">Add a box</option>
         {state.boxes.map(b=><option key={b.id} value={b.id}>Reconnect {b.name||b.id}</option>)}
        </select></label>
        {restore&&<p>For a reset TV or changed address. Gander must match its saved serial. Pairing does not deploy apps or restore sign-ins.</p>}
        <div className="steps">
          <div><b>1</b><span>Enable developer options, wireless debugging, and USB debugging (no USB cable needed) on the TV.</span></div>
          <div><b>2</b><span>Open “Pair device with pairing code”, then pair here.</span></div>
          <div><b>3</b><span>Connect using the IP or IP:port shown on the main wireless debugging screen.</span></div>
        </div>
        <label>Pairing popup IP:port<input value={pairAddr} onChange={e => setPairAddr(e.target.value)} placeholder="192.168.1.50:37123" /></label>
        <label>Pairing code<input disabled={pairingNow} type="password" autoComplete="off" inputMode="numeric" maxLength={6} value={pairCode} onChange={e => setPairCode(e.target.value)} placeholder="Six digits from the TV" /></label>
        <button disabled={pairingNow||!pairAddr.trim()||!/^\d{6}$/.test(pairCode)} onClick={pair}>{pairingNow?'Pairing…':'Pair'}</button>
        <hr />
        <label>Connect address<input value={connectAddr} onChange={e => setConnectAddr(e.target.value)} placeholder="192.168.1.50 or 192.168.1.50:45555" /></label>
        <button className="primary" disabled={pairingNow||!connectAddr.trim()} onClick={() => restore?runOp('/api/boxes/reconnect',{box:restore,address:connectAddr.trim()}):runOp('/api/boxes/connect', { address: connectAddr })}>{restore?'Verify and reconnect':'Connect + remember'}</button>
        <div className="cardhead slim"><h3>mDNS discovery</h3><button className="ghost" onClick={discover} disabled={scanning}>{scanning ? 'Scanning…' : 'Scan'}</button></div>
        <div className="discovery">{discovered.map(d => <button key={d.address} onClick={() => setConnectAddr(d.address)}>{d.name}<small>{d.address}</small></button>)}</div>
      </div>
    </section>

    {selected && <section className="card livecontrol">
      <div className="controlscreen">
        {shotTick?<img key={shotTick + selected} src={`/api/boxes/screenshot?box=${encodeURIComponent(selected)}&t=${shotTick}`} alt="TV screen unavailable" onError={()=>setShotTick(0)} />:<button className="screenpreview" onClick={()=>setShotTick(Date.now())}><Monitor/>Show selected TV screen</button>}
      </div>
      <div className="controlpanel">
        <div className="cardhead"><h2>Live remote</h2><button className="ghost" onClick={() => setShotTick(Date.now())}>Refresh screen</button></div>
        <p className="muted">{selDetail?.online ? `${selDetail.model || ''} · ${selDetail.foreground || 'foreground unknown'}` : 'Screen refreshes after each key.'}</p>
        <strong>TumbleTV</strong><p className="muted">Open on {state.boxes.find(b=>b.id===selected)?.name||'this TV'}. This can interrupt playback.</p>
        <div className="buttonrow">{['Guide','Favorites','Sports','Movies','Series','Search','Settings'].map(t=><button key={t} disabled={!state.boxes.find(b=>b.id===selected)?.serial} onClick={()=>control('tumble-tab',t)}>{t}</button>)}</div>
        <div className="dpad">
          <span /><button onClick={() => key('up')}>↑</button><span />
          <button onClick={() => key('left')}>←</button><button className="ok" onClick={() => key('center')}>OK</button><button onClick={() => key('right')}>→</button>
          <span /><button onClick={() => key('down')}>↓</button><span />
        </div>
        <div className="buttonrow">
          <button onClick={() => key('back')}>Back</button><button onClick={() => key('home')}>Home</button><button onClick={() => key('menu')}>Menu</button><button onClick={() => key('playpause')}>Play/Pause</button>
        </div>
        <div className="buttonrow">
          <button onClick={() => control('wake')}>Wake</button><button onClick={() => control('sleep')}>Sleep</button><button className="danger" onClick={() => confirm('Reboot box?') && control('reboot')}>Reboot</button>
        </div>
        <label>Type text<input value={textValue} onChange={e => setTextValue(e.target.value)} placeholder="text for focused field" /></label>
        <button onClick={() => control('text', textValue)}>Send text</button>
        <label>Launch package<input value={launchPkg} onChange={e => setLaunchPkg(e.target.value)} placeholder="tv.own.owntv" /></label>
        <button onClick={() => control('launch', launchPkg)}>Launch app</button>
      </div>
    </section>}
  </>;

  function key(k: string) {
    runOp('/api/boxes/control', { box: selected, action: 'key', value: k }, () => setShotTick(Date.now()));
  }
  function control(action: string, value = '') {
    runOp('/api/boxes/control', { box: selected, action, value }, () => setShotTick(Date.now()));
  }
}

type ProvisionPlan = { remove?: string[]; apps?: string[]; launcher?: string; dryRun?: boolean; reboot?: boolean };
const provisionPlanKey = 'gander-provision-plan';
const removalSelections: Record<string, string[]> = {};
function loadProvisionPlan(): ProvisionPlan {
  try { return JSON.parse(sessionStorage.getItem(provisionPlanKey) || '{}') as ProvisionPlan; } catch { return {}; }
}

function FamilySetup({state,runOp,design}:{state:AppState;runOp:(path:string,body:any)=>Promise<void>;design?:Design}){
 type Preset={label:string;apps?:string[];home?:boolean;status?:string;at?:number;free?:number}
 const standard=['qlauncher','tiviate','electriceel']
 const available=state.catalog.filter(a=>a.enabled&&((a.homeTile&&a.kind!=="launcher"&&a.packageName)||[...standard,'tumbletv','cannoli','jellyfin'].includes(a.id)))
 const [layout,include]=useState(!!design)
 const [apps,pick]=useState(()=>(design?['qlauncher',...design.Order]:standard).filter(id=>available.some(a=>a.id===id)))
 const [book,setBook]=useState<{devices:Preset[];profiles:Preset[]}>()
 const [label,nameBox]=useState(''),[preset,namePreset]=useState(''),[feedback,tell]=useState('')
 const reload=()=>api('/api/family/book').then(setBook).catch(()=>tell('Cannot load recipient records. Reopen this page before setup.'))
 useEffect(()=>{void reload()},[])
 function choose(p:Preset){
  const ids=p.apps||[]
  if(ids.some(id=>!available.some(a=>a.id===id))){tell('A required app is disabled. Enable it in Apps first.');return}
  pick(ids);setHome(!!p.home);show(false);tell('Selected '+p.label+'. Review the apps before applying.')
 }
 async function savePreset(del=false){
  wait(true)
  try{await api('/api/family/profile',{label:preset.trim(),apps,home:activate,delete:del});namePreset('');tell(del?'Preset removed.':'Preset saved.');await reload()}
  catch(e){tell((e as Error).message)}finally{wait(false)}
 }
 const [address,setAddress]=useState(''),[pairing,pair]=useState(''),[code,setCode]=useState('')
 const [home,setHome]=useState(true),[busy,wait]=useState(false),[message,note]=useState(''),[review,show]=useState(false)
 const [device,setDevice]=useState<{model:string;android:string;fingerprint:string;sweep:{standard:BloatPkg[];optional:BloatPkg[];other:BloatPkg[]};known:Preset;free:number;handoff?:{Missing:string[];Home:boolean;Fallback:boolean;Factory:number;Free:number}}>()
 const [remove,select]=useState<string[]>([])
 const protectedIds=new Set(apps)
 protectedIds.forEach(id=>state.catalog.find(a=>a.id===id)?.dependsOn?.forEach(dep=>protectedIds.add(dep)))
 const keepPackages=new Set(state.catalog.filter(a=>protectedIds.has(a.id)).map(a=>a.packageName))
 const visible=(p:BloatPkg)=>!keepPackages.has(p.package)
 const standardRows=device?.sweep.standard.filter(visible)||[]
 const options=device?.sweep.optional.filter(visible)||[]
 const others=device?.sweep.other.filter(visible)||[]
 const checked=[...standardRows,...options].filter(p=>remove.includes(p.package))
 const cleanRow=(p:BloatPkg)=><label className="check" key={p.package}><input disabled={busy} type="checkbox" checked={remove.includes(p.package)} onChange={()=>{select(toggleId(remove,p.package));show(false)}}/><span>{p.label}<small>{p.kind} · {p.package}</small></span></label>
 const activate=home&&apps.includes('qlauncher')
 const compatible=design&&activate&&apps.length===design.Order.length+1&&design.Order.every(id=>apps.includes(id))
 async function inspect(pairOnly:boolean){
  wait(true);note('');setDevice(undefined);select([]);show(false)
  try{
   if(pairOnly){await api('/api/family/pair',{pair:pairing,code});note('Paired. Enter the connect address from the main Wireless debugging screen.')}
   else {const d=await api('/api/family/inspect',{address});setDevice(d);nameBox(d.known.label||'');select(d.sweep.standard.map((p:BloatPkg)=>p.package))}
  }catch(e){note(pairOnly?'Pairing failed. Check the pairing address and code.':(e as Error).message)}
  finally{setCode('');wait(false)}
 }
 return <div className="overview">
 <header className="ovhead"><div><h1>Friends &amp; Family</h1><p>Prepare one local TV at a time. Recipients sign in on their own device.</p></div><span className="pill"><ShieldCheck size={15}/> Outside household updates</span></header>
 <section className="card"><h2>Recipient devices {book&&' · '+book.devices.length}</h2>
 <p>Local records only. No saved connection addresses, household playlists or background check-ins.</p>
 {book?.devices.length===0&&<p>Apply a setup to add the first device.</p>}
 {book?.devices.map(d=><div className="recipientRow" key={d.label}><Monitor size={19}/><div><strong>{d.label}</strong><small>{d.at?new Date(d.at*1000).toLocaleDateString()+' · '+d.free+' MiB free at setup':'No live connection'}</small></div><span>{d.status}</span>{d.apps?.length?<button disabled={busy} onClick={()=>choose(d)}>Reuse app choices</button>:null}</div>)}
 </section>
 <section className="card"><h2>Setup presets</h2>
 <div className="buttonrow">{[{label:'Standard',apps:standard,home:true},{label:'Essentials',apps:['qlauncher','tiviate'],home:true},{label:'TumbleTV kit',apps:['qlauncher','tumbletv','electriceel'],home:true},...(book?.profiles||[])].map((p,i)=><button key={i} disabled={busy} onClick={()=>choose(p)}>{p.label}</button>)}</div>
 <p>Clean start is on by default. Inspect the TV to see which bundled apps are selected for removal. Presets save app choices and Home only.</p>
 <div className="buttonrow"><input style={{maxWidth:290}} aria-label="Preset name" placeholder="Custom preset name" maxLength={40} value={preset} onChange={e=>namePreset(e.target.value)}/>
 <button disabled={busy||!book||!preset.trim()||!apps.length} onClick={()=>savePreset()}>{book?.profiles.some(p=>p.label.toLowerCase()===preset.trim().toLowerCase())?'Update preset':'Save current choices'}</button>
 {book?.profiles.some(p=>p.label.toLowerCase()===preset.trim().toLowerCase())&&<button className="danger" disabled={busy} onClick={()=>{if(confirm('Remove this preset? Existing devices will not change.'))void savePreset(true)}}>Remove preset</button>}</div>
 {feedback&&<p role="status">{feedback}</p>}</section>
 <div className="grid two">
 <section className="card"><h2>Connect once</h2>
 <p>Use a new or factory-reset box. Finish Android setup first. This workflow does not erase previous sign-ins.</p>
 <details><summary>Pair with a code</summary>
 <label>Pairing IP and port<input disabled={busy} value={pairing} onChange={e=>pair(e.target.value)}/></label>
 <label>Temporary pairing code<input autoComplete="off" type="password" inputMode="numeric" maxLength={6} value={code} onChange={e=>setCode(e.target.value)}/></label>
 <button disabled={busy||!pairing||!/^\d{6}$/.test(code)} onClick={()=>inspect(true)}>Pair only</button></details>
 <label>Connect IP and port<input disabled={busy} placeholder="Address shown under Wireless debugging" value={address} onChange={e=>{setAddress(e.target.value);setDevice(undefined);select([]);show(false);note('')}}/></label>
 <button disabled={!address||busy} onClick={()=>inspect(false)}>{busy?'Working…':'Inspect without saving'}</button>
 {message&&<p role="status">{message}</p>}
 {device&&<><h3>{device.model} · Android {device.android}</h3>
 {device.handoff&&<div className="verification"><b>Handoff check · {device.known.label}</b>
 <p>{device.handoff.Missing.length?'Missing or disabled: '+device.handoff.Missing.join(', '):'Saved apps enabled'}</p>
 <p>{!device.known.home?'Original launcher requested':device.handoff.Home?'QLauncher route configured':'Check QLauncher routing'} · {device.handoff.Fallback?'Stock fallback available':'Check stock fallback'}</p>
 <p>{device.handoff.Factory} recommended cleanup items remaining</p>
 <small>Compared with the last recipient setup. Test the remote and review accounts on the TV before revoking debugging.</small></div>}
 <p className={device.free<350?'warning':''}>{device.free<0?'Storage unknown':device.free+' MiB free'} · 350 MiB minimum</p>
 <label>Device label<input placeholder="Room or nickname only" maxLength={40} value={label} onChange={e=>{nameBox(e.target.value);show(false)}}/></label>
 <h3>Clean start · {checked.length} selected</h3>
 <p>Apps install first. Checked bundles are then removed or disabled for the main profile. Android, updates, remote controls and fallback Home stay in place.</p>
 <div className="buttonrow"><button disabled={busy} onClick={()=>{select(standardRows.map(p=>p.package));show(false)}}>Recommended cleanup</button><button disabled={busy} onClick={()=>{select([]);show(false)}}>Keep all</button></div>
 {standardRows.length===0?<p>No known bundles enabled.</p>:<details open><summary>Bundled apps &amp; promotions · {standardRows.length}</summary>{standardRows.map(cleanRow)}</details>}
 {options.length>0&&<details><summary>Optional features · {options.length}</summary><p>Kept by default. Removing Cast or Search can affect TV features.</p>{options.map(cleanRow)}</details>}
 {others.length>0&&<details open><summary>Review on TV · {others.length}</summary><p>These are outside the cleanup list. Check them in Android Settings before handoff.</p>{others.map(p=><p key={p.package}>{p.label}<small>{p.package}</small></p>)}</details>}</>}
 </section>
 <section className="card"><h2>Apps for the recipient</h2><p>Install the apps only. The recipient signs in to their own services on the TV.</p>
 {available.some(a=>a.id==='tiviate')?<p>Tiviate is the family default. Choose “Easier with your phone” in Tiviate to add a playlist from a phone on the same Wi-Fi.</p>:<p className="warning">Tiviate is unavailable. Enable it in Apps or choose another player.</p>}
 {available.map(a=><label className="check" key={a.id}><input type="checkbox" checked={apps.includes(a.id)} onChange={()=>{pick(toggleId(apps,a.id));show(false)}}/><span>{a.name}<small>{a.kind}</small></span></label>)}
 {apps.includes('silo')&&<p>Silo will install without account setup. Check for an existing session before handoff. The recipient signs in on the TV.</p>}
 {apps.includes('qlauncher')&&<label className="check"><input type="checkbox" checked={home} onChange={e=>{setHome(e.target.checked);show(false)}}/>Make QLauncher the Home screen</label>}
 <p>Gander keeps a local package backup. No fleet enrollment, scheduled updates, household backups or ChanMesh sign-in.</p>
 {design&&<label className="check"><input type="checkbox" disabled={!compatible||busy} checked={!!compatible&&layout} onChange={e=>{include(e.target.checked);show(false)}}/>{design.Palette} · New QLauncher installations only. Confirm the generated layout on TV. {!compatible&&'Restore the blueprint apps and Home to include it.'}</label>}
 {!review?<button className="primary" disabled={!book||!device||device.free<350||!label.trim()||busy||!apps.length} onClick={()=>show(true)}>Review setup</button>:device&&<>
 <div className="warning">Apply to {device.model} at {address}: install {state.catalog.filter(a=>protectedIds.has(a.id)).map(a=>a.name).join(', ')}. {activate?'Activate QLauncher.':'Keep the current launcher.'}
 <p>Remove or disable ({checked.length}): {checked.map(p=>p.label).join(', ')||'None'}.</p>
 {others.length>0&&<p>Left for manual review: {others.map(p=>p.label).join(', ')}.</p>}</div>
 <p>Save “{label.trim()}” to recipient devices only.</p>
 {compatible&&layout&&<p>Open {design?.Palette} layout for on-TV confirmation. No sign-ins included.</p>}
 <div className="buttonrow"><button onClick={()=>show(false)}>Back</button><button className="primary" disabled={busy} onClick={async()=>{wait(true);try{await runOp('/api/family/apply',{label:label.trim(),address,fingerprint:device.fingerprint,apps,remove:checked.map(p=>p.package),home:activate,design:compatible&&layout?design:undefined})}finally{wait(false);show(false)}}}>Apply to this box</button></div></>}
 </section></div>
 <section className="card"><h2>Before it leaves</h2><ol><li>Finish pending Android updates. Restart and check the Home button, remote and installed apps.</li><li>Inspect again to catch bundles restored during setup. Review remaining apps in Settings.</li><li>Confirm no home accounts or playlists are present. Leave provider sign-in to the recipient.</li><li>Forget the paired computer, revoke debugging authorizations and turn off USB and wireless debugging.</li><li>Forget your home Wi-Fi network last.</li></ol></section>
 </div>
}

function ProvisionPage({ state, selected, setSelected, runOp }: { state: AppState; selected: string; setSelected: (s: string) => void; runOp: (path: string, body: any) => Promise<void> }) {
  const [initialPlan] = useState(loadProvisionPlan);
  const [bloat, setBloat] = useState<BloatPkg[]>([]);
  const [bloatLoading, setBloatLoading] = useState(false);
  const [bloatError, setBloatError] = useState('');
  const [remove, setRemove] = useState<string[]>(removalSelections[selected] || []);
  const [apps, setApps] = useState<string[]>(initialPlan.apps || ['qlauncher']);
  const [launcher, setLauncher] = useState(initialPlan.launcher ?? 'qlauncher');
  const [dryRun, setDryRun] = useState(initialPlan.dryRun ?? true);
  const [reboot, setReboot] = useState(initialPlan.reboot ?? false);
  const [wifiReset, setWifiReset] = useState(false);
  useEffect(() => {
    if (!selected) { setBloat([]); return; }
    let active = true;
    setBloatLoading(true);
    setBloatError('');
    setRemove(removalSelections[selected] || []);
    api<BloatPkg[]>(`/api/boxes/debloat?box=${encodeURIComponent(selected)}`).then(list => {
      if (!active) return;
      setBloat(list);
      setRemove(current => {
        const next = current.filter(pkg => list.some(candidate => candidate.package === pkg));
        removalSelections[selected] = next;
        return next;
      });
    }).catch(e => { if (active) { setBloat([]); setBloatError((e as Error).message); } }).finally(() => { if (active) setBloatLoading(false); });
    return () => { active = false; };
  }, [selected]);
  useEffect(() => { setWifiReset(false); }, [selected]);
  useEffect(() => {
    try { sessionStorage.setItem(provisionPlanKey, JSON.stringify({ remove, apps, launcher, dryRun, reboot })); } catch { }
  }, [remove, apps, launcher, dryRun, reboot]);
  const launcherOptions = state.catalog.filter(a => a.kind === 'launcher');
  const activeLauncher = launcherOptions.some(a => a.id === launcher) ? launcher : '';
  function toggle(list: string[], set: (v: string[]) => void, id: string) { set(list.includes(id) ? list.filter(x => x !== id) : [...list, id]); }
  function toggleRemove(id: string) {
    const next = remove.includes(id) ? remove.filter(x => x !== id) : [...remove, id];
    removalSelections[selected] = next;
    setRemove(next);
  }
  return <>
    <section className="hero compact"><div><h1>Provision a box</h1><p>Backup first, remove reversible bloat, install current FOSS releases, and optionally set a launcher.</p></div></section>
    <section className="grid two">
      <div className="card">
        <h2>Workflow</h2>
        <label>Target box<select value={selected} onChange={e => setSelected(e.target.value)}>{state.boxes.map(b => <option key={b.id} value={b.id}>{b.name || b.model || b.id}</option>)}</select></label>
        <label className="check"><input type="checkbox" checked={dryRun} onChange={e => setDryRun(e.target.checked)} /> Dry run first</label>
        <label className="check"><input type="checkbox" checked={reboot} onChange={e => setReboot(e.target.checked)} /> Reboot when finished</label>
        <label className="check danger-text"><input type="checkbox" checked={wifiReset} onChange={e => setWifiReset(e.target.checked)} /> Allow risky stock Home fallback even if Wi-Fi may be reset</label>
        <div className="buttonrow">
          <button className="primary" disabled={!selected || bloatLoading || !!bloatError} onClick={() => runOp('/api/provision', { ip: selected, dryRun, remove, reboot, installApps: apps, setLauncher: activeLauncher, allowWiFiReset: wifiReset })}>Run provisioning</button>
          <button className="ghost" disabled={!selected} onClick={() => confirm('Reinstall apps removed since the most recent backup?') && runOp('/api/restore', { box: selected, latest: true })}>Restore recently removed apps</button>
          <button className="ghost" disabled={!selected} onClick={() => confirm('Restore packages from first backup?') && runOp('/api/restore', { box: selected })}>Restore original backup</button>
        </div>
        <p className="muted">Package restores reinstall removed apps; they do not uninstall newly installed launchers or rewrite launcher/configuration choices. Stock Home, Settings, and setup recovery remain protected.</p>
      </div>
      <div className="card">
        <h2>Apps to install</h2>
        <div className="applist">{state.catalog.filter(a => a.enabled).map(app => <label key={app.id} className="check"><input type="checkbox" checked={apps.includes(app.id)} onChange={() => toggle(apps, setApps, app.id)} /><span><b>{app.name}</b><small>{app.kind} · {app.license || 'license unknown'}</small></span></label>)}</div>
        <label>Launcher to activate<select value={activeLauncher} onChange={e => setLauncher(e.target.value)}><option value="">Do not change launcher</option>{launcherOptions.map(a => <option key={a.id} value={a.id}>{a.name}</option>)}</select></label>
      </div>
    </section>
    <section className="card">
      <h2>Safe debloat candidates on this box</h2>
      <p className="muted">Queried live from the selected box. User-installed apps, curated factory bloat, and nonessential launchable apps are eligible; Home, Settings, setup, Play Store, and core Google services stay protected.</p>
      {bloatLoading && <p className="muted">Inspecting installed packages…</p>}
      {bloatError && <p className="error">{bloatError}</p>}
      {!bloatLoading && !bloatError && <div className="bloatgrid">{bloat.map(pkg => <label key={pkg.package} className="check"><input type="checkbox" checked={remove.includes(pkg.package)} onChange={() => toggleRemove(pkg.package)} /><span><b>{pkg.label || pkg.package}</b><small>{pkg.kind ? `${pkg.kind} · ` : ''}{pkg.package}</small></span></label>)}</div>}
    </section>
  </>;
}

function CatalogPage({ state, selected, runOp, loadState, notify }: { state: AppState; selected: string; runOp: (path: string, body: any) => Promise<void>; loadState: () => Promise<void>; notify: (s: string) => void }) {
  const editFormRef = useRef<HTMLFormElement>(null);
  const [statuses, setStatuses] = useState<CatalogStatus[]>([]);
  const [loading, setLoading] = useState(false);
  const [editing, setEditing] = useState<CatalogApp>({ id: '', name: '', kind: 'utility', repo: '', enabled: true, license: '' });
  const [desired, setDesired] = useState<string[]>(state.desiredApps || []);
  useEffect(() => { setDesired(state.desiredApps || []); }, [state.desiredApps]);
  async function refresh() {
    setLoading(true);
    try { setStatuses(await api<CatalogStatus[]>('/api/catalog/status')); } catch (e) { notify((e as Error).message); } finally { setLoading(false); }
  }
  useEffect(() => { refresh(); }, []);
  useEffect(() => { if (editing.id) editFormRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }); }, [editing.id]);
  async function saveApp(e: FormEvent) {
    e.preventDefault();
    try {
      await api('/api/catalog/save', editing);
      await loadState();
      setEditing({ id: '', name: '', kind: 'utility', repo: '', enabled: true, license: '' });
      notify('Catalog entry saved');
      refresh();
    } catch (e) { notify((e as Error).message); }
  }
  async function saveDesired(ids: string[]) {
    setDesired(ids);
    await api('/api/state/desired', { apps: ids });
    notify('Fleet desired apps saved');
  }
  return <>
    <section className="hero compact"><div><h1>Open-source app catalog</h1><p>Track GitHub releases, choose the right APK for each box, and enforce desired state.</p></div><button onClick={refresh}>{loading ? 'Checking…' : 'Refresh releases'}</button></section>
    <section className="card">
      <div className="table catalogtable">
        <div className="tr head"><span>App</span><span>Kind</span><span>Release</span><span>Package</span><span>Desired</span><span /></div>
        {statuses.map(app => <div className="tr" key={app.id}>
          <span><b>{app.name}</b><small>{app.repo || app.directUrl}</small><small className={app.error ? 'badtext' : 'muted'}>{app.error || app.notes}</small></span>
          <span>{app.kind}</span>
          <span>{app.version || '–'}<small>{app.asset}</small></span>
          <span><small>{app.packageName || 'learned on install'}</small></span>
          <span><input type="checkbox" checked={desired.includes(app.id)} onChange={() => saveDesired(desired.includes(app.id) ? desired.filter(x => x !== app.id) : [...desired, app.id])} /></span>
          <span className="rowactions"><button onClick={() => setEditing(app)}>Edit</button><button disabled={!selected || !!app.error} onClick={() => runOp('/api/catalog/install', { box: selected, apps: [app.id] })}>Install</button></span>
        </div>)}
      </div>
    </section>
    <section className="grid two">
      <form className="card" ref={editFormRef} onSubmit={saveApp}>
        <h2>{editing.id ? 'Edit catalog app' : 'Add catalog app'}</h2>
        <label>Name<input required value={editing.name} onChange={e => setEditing({ ...editing, name: e.target.value })} /></label>
        <label>Kind<select value={editing.kind} onChange={e => setEditing({ ...editing, kind: e.target.value })}><option>launcher</option><option>iptv</option><option>media</option><option>utility</option></select></label>
        <label>GitHub repo<input value={editing.repo || ''} onChange={e => setEditing({ ...editing, repo: e.target.value })} placeholder="owner/repo" /></label>
        <label>Direct APK URL<input value={editing.directUrl || ''} onChange={e => setEditing({ ...editing, directUrl: e.target.value })} placeholder="optional alternative to GitHub" /></label>
        <label>Asset contains<input value={editing.assetMatch || ''} onChange={e => setEditing({ ...editing, assetMatch: e.target.value })} placeholder="universal, arm64-v8a, release…" /></label>
        <label>Package name<input value={editing.packageName || ''} onChange={e => setEditing({ ...editing, packageName: e.target.value })} placeholder="auto-detected when blank" /></label>
        <label>License<input value={editing.license || ''} onChange={e => setEditing({ ...editing, license: e.target.value })} placeholder="GPL-3.0, MIT, Apache-2.0…" /></label>
        <label>Notes<textarea value={editing.notes || ''} onChange={e => setEditing({ ...editing, notes: e.target.value })} /></label>
        <label className="check"><input type="checkbox" checked={editing.enabled} onChange={e => setEditing({ ...editing, enabled: e.target.checked })} /> Enabled</label>
        <label className="check"><input type="checkbox" checked={!!editing.homeTile} disabled={editing.kind==='launcher'||!editing.packageName} onChange={e=>setEditing({...editing,homeTile:e.target.checked})}/> Offer in Home and Friends &amp; Family (requires package name)</label>
        <label className="check"><input type="checkbox" checked={!!editing.prerelease} onChange={e => setEditing({ ...editing, prerelease: e.target.checked })} /> Track newest prerelease</label>
        <label className="check"><input type="checkbox" checked={!!editing.replaceMismatch} onChange={e => setEditing({ ...editing, replaceMismatch: e.target.checked })} /> Allow desired-state repair to replace a same-version install when its APK differs</label>
        <label>Launcher automation<select value={editing.setupAutomation || ''} onChange={e => setEditing({ ...editing, setupAutomation: e.target.value })}><option value="">None</option><option value="qlauncher">QLauncher safe setup/home override</option></select></label>
        <label>Player config integration<select value={editing.configProtocol || ''} onChange={e => setEditing({ ...editing, configProtocol: e.target.value })}><option value="">None</option><option value="tumbletv-config">TumbleTV-compatible config intent</option></select></label>
        {!!editing.configProtocol && <label>Config activity<input required value={editing.configActivity || ''} onChange={e => setEditing({ ...editing, configActivity: e.target.value })} placeholder="tv.vanilla.live/.MainActivity" /></label>}
        <div className="buttonrow"><button className="primary">Save</button><button type="button" className="ghost" onClick={() => setEditing({ id: '', name: '', kind: 'utility', repo: '', enabled: true })}>Clear</button></div>
      </form>
      <div className="card">
        <h2>Desired state</h2>
        <p className="muted">Desired apps are fleet defaults. Box-specific app sets and automatic repair policies come next; manual enforcement is available now.</p>
        <button className="primary" disabled={!selected || !desired.length} onClick={() => runOp('/api/fleet/desired/enforce', { box: selected, apps: desired })}>Enforce desired apps on selected box</button>
        <h3>Catalog policy</h3>
        <p className="muted">Only FOSS/free software belongs in the curated public catalog. Paid unlocks, subscription DRM, piracy sources, and grey-market IPTV services are explicitly out of scope.</p>
      </div>
    </section>
  </>;
}

function ConfigsPage({ state, selected, runOp, notify }: { state: AppState; selected: string; runOp: (path: string, body: any) => Promise<void>; notify: (s: string) => void }) {
  const [items, setItems] = useState<ConfigArtifact[]>([]);
  const [app, setApp] = useState('misc');
  const [file, setFile] = useState<File | null>(null);
  const [fileKey, setFileKey] = useState(0);
  async function load() { try { setItems(await api<ConfigArtifact[]>('/api/configs')); } catch (e) { notify((e as Error).message); } }
  useEffect(() => { load(); }, []);
  async function upload() {
    if (!file) return;
    const form = new FormData();
    form.set('app', app);
    form.set('file', file);
    await apiForm('/api/configs/upload', form);
    setFile(null);
    setFileKey(k => k + 1);
    await load();
    notify('Config uploaded');
  }
  const folderOptions: Array<{ id: string; label: string }> = [];
  const addFolder = (id: string, label: string) => {
    if (id && !folderOptions.some(option => option.id === id)) folderOptions.push({ id, label });
  };
  addFolder('misc', 'misc');
  state.catalog.forEach(appEntry => addFolder(appEntry.id, appEntry.name));
  (state.configAdapters || []).forEach(adapter => addFolder(adapter.appId, `${adapter.name} (${adapter.appId})`));
  return <>
    <section className="hero compact"><div><h1>Config library</h1><p>Versioned local storage for launcher and app backups, with capture/stage/push workflows.</p></div></section>
    <section className="grid two">
      <div className="card">
        <h2>Library actions</h2>
        <div className="buttonrow"><button disabled={!selected} onClick={() => runOp('/api/configs/pull', { box: selected })}>Pull supported exports from selected box</button>{(state.configAdapters || []).some(a => a.enabled && a.automation === 'qlauncher') && <button disabled={!selected} onClick={() => runOp('/api/configs/qlauncher/capture', { box: selected })}>Capture QLauncher layout</button>}</div>
        <hr />
        <label>App/folder<select value={app} onChange={e => setApp(e.target.value)}>{folderOptions.map(option => <option key={option.id} value={option.id}>{option.label}</option>)}</select></label>
        <label>Upload config/input file<input key={fileKey} type="file" onChange={e => setFile(e.target.files?.[0] || null)} /></label>
        <button onClick={upload} disabled={!file}>Upload to library</button>
      </div>
      <div className="card">
        <h2>How restore works</h2>
        <p className="muted">QLauncher has a proven automated encrypted export/import path. Other apps use the explicit adapters configured on the Integrations page; without a documented import activity they are only staged for the app's own restore flow. Gander will not pretend unknown apps can be configured silently.</p>
      </div>
    </section>
    <section className="card">
      <div className="cardhead"><h2>Files</h2><button className="ghost" onClick={load}>Refresh</button></div>
      <div className="table filetable">
        <div className="tr head"><span>Name</span><span>App</span><span>Size</span><span>Modified</span><span /></div>
        {items.map(item => <div className="tr" key={item.app + '/' + item.name}>
          <span><b>{item.name}</b></span><span>{item.app}</span><span>{fmtSize(item.size)}</span><span>{new Date(item.modified).toLocaleString()}</span>
          <span className="rowactions"><a href={`/api/configs/download?app=${encodeURIComponent(item.app)}&name=${encodeURIComponent(item.name)}`}>Download</a><button disabled={!selected} onClick={() => runOp('/api/configs/push', { box: selected, app: item.app, name: item.name })}>Push</button><button className="danger ghost" onClick={async () => { if (confirm('Delete artifact?')) { await api('/api/configs/delete', { app: item.app, name: item.name }); load(); } }}>Delete</button></span>
        </div>)}
        {!items.length && <p className="muted">No config artifacts yet.</p>}
      </div>
    </section>
  </>;
}

function IntegrationsPage({ state, loadState, notify }: { state: AppState; loadState: () => Promise<void>; notify: (s: string) => void }) {
  const [cm, setCm] = useState<ChanMeshSettings>({ sharedDeviceName: 'gander-shared' });
  const [adapter, setAdapter] = useState<ConfigAdapter | null>(null);
  const [editingExistingAdapter, setEditingExistingAdapter] = useState(false);
  const [extensionsText, setExtensionsText] = useState('');
  const [searchDirsText, setSearchDirsText] = useState('');
  useEffect(() => { api<ChanMeshSettings>('/api/settings/chanmesh').then(setCm).catch(() => { }); }, []);
  const [vpn, setVpn] = useState<{ url?: string; password?: string; homeHosts?: string; saved?: boolean }>({});
  useEffect(() => { api('/api/settings/vpn').then(setVpn).catch(() => { }); }, []);
  async function saveVpn(thenTest: boolean) {
    try {
      await api('/api/settings/vpn', { url: vpn.url || '', password: vpn.password || '', homeHosts: vpn.homeHosts || '' });
      setVpn({ ...(await api('/api/settings/vpn')), password: '' });
      if (!thenTest) return notify('VPN manager saved');
      const r = await api<any>('/api/settings/vpn/test', {});
      notify(`Connected. The VPN manager has ${r.peers} peer${r.peers === 1 ? '' : 's'}.`);
    } catch (e) { notify((e as Error).message); }
  }
  async function save() {
    try { await api('/api/settings/chanmesh', cm); notify('ChanMesh settings saved'); } catch (e) { notify((e as Error).message); }
  }
  async function test() {
    try { const r = await api<any>('/api/chanmesh/test', {}); notify(`${r.status} from ${r.url}`); } catch (e) { notify((e as Error).message); }
  }
  async function saveBoxUser(box: BoxRecord, chanmeshUser: string) {
    try { await api('/api/boxes/update', { ...box, chanmeshUser }); notify(`ChanMesh login saved for ${box.name || box.id}`); } catch (e) { notify((e as Error).message); }
  }
  function lines(value: string) { return value.split(/[\n,]+/).map(x => x.trim()).filter(Boolean); }
  function editAdapter(item: ConfigAdapter) {
    setAdapter({ ...item, extensions: [...item.extensions], searchDirs: [...item.searchDirs] });
    setEditingExistingAdapter(true);
    setExtensionsText(item.extensions.join(', '));
    setSearchDirsText(item.searchDirs.join('\n'));
  }
  function newAdapter() {
    setAdapter({ id: '', name: '', appId: 'misc', enabled: true, extensions: [], searchDirs: ['/sdcard/Download'], remoteDir: '/sdcard/Download/Gander' });
    setEditingExistingAdapter(false);
    setExtensionsText('');
    setSearchDirsText('/sdcard/Download');
  }
  async function saveAdapter(e: FormEvent) {
    e.preventDefault();
    if (!adapter) return;
    try {
      await api('/api/config-adapters/save', { ...adapter, extensions: lines(extensionsText), searchDirs: lines(searchDirsText) });
      await loadState();
      setAdapter(null);
      setEditingExistingAdapter(false);
      notify('Config adapter saved');
    } catch (err) { notify((err as Error).message); }
  }
  async function deleteAdapter(id: string) {
    if (!confirm('Delete this config adapter? Files already in the library stay there.')) return;
    try { await api('/api/config-adapters/delete', { id }); await loadState(); notify('Config adapter deleted'); } catch (e) { notify((e as Error).message); }
  }
  const adapters = state.configAdapters || [];
  return <>
    <section className="hero compact"><div><h1>Integrations</h1><p>Optional services remain optional. Gander is useful without ChanMesh or any particular IPTV player.</p></div></section>
    <section className="grid two">
      <div className="card">
        <h2>ChanMesh</h2>
        <label>Server URL<input value={cm.url || ''} onChange={e => setCm({ ...cm, url: e.target.value })} placeholder="http://chanmesh.lan:8080" /></label>
        <label>Admin username<input value={cm.username || ''} onChange={e => setCm({ ...cm, username: e.target.value })} /></label>
        <label>Admin password<input type="password" value={cm.password || ''} onChange={e => setCm({ ...cm, password: e.target.value })} placeholder="leave blank to keep saved password" /></label>
        <label>Shared device/login name<input value={cm.sharedDeviceName || ''} onChange={e => setCm({ ...cm, sharedDeviceName: e.target.value })} /></label>
        <label className="check"><input type="checkbox" checked={!!cm.autoSync} onChange={e => setCm({ ...cm, autoSync: e.target.checked })} /> Automatically use ChanMesh credentials for IPTV player provisioning</label>
        <div className="buttonrow"><button className="primary" onClick={save}>Save</button><button onClick={test}>Test connection</button></div>
      </div>
      <div className="card">
        <h2>VPN manager</h2>
        <p className="muted">Optional. With a wg-easy server on your network, Box setup can create and revoke a WireGuard tunnel for each box by itself. The password is stored encrypted on this server and never shown again.</p>
        <label>wg-easy address<input value={vpn.url || ''} onChange={e => setVpn({ ...vpn, url: e.target.value })} placeholder="http://192.168.1.10:51821" /></label>
        <label>Password<input type="password" autoComplete="new-password" value={vpn.password || ''} onChange={e => setVpn({ ...vpn, password: e.target.value })} placeholder={vpn.saved ? 'leave blank to keep saved password' : ''} /></label>
        <label>Other home addresses for the tunnel<input value={vpn.homeHosts || ''} onChange={e => setVpn({ ...vpn, homeHosts: e.target.value })} placeholder="192.168.1.20, 192.168.1.30" /><small>The ChanMesh server is always included. Add other private addresses a travelling box should reach.</small></label>
        <div className="buttonrow"><button className="primary" onClick={() => saveVpn(false)}>Save</button><button onClick={() => saveVpn(true)}>Save and test</button></div>
      </div>
      <div className="card">
        <h2>Box device logins</h2>
        <p className="muted">Blank uses the shared login. Set a box-specific username to preserve that device's category, adult-content, playback, or revocation policy in ChanMesh.</p>
        {state.boxes.map(box => <label key={box.id}>{box.name || box.id}<input defaultValue={box.chanmeshUser || ''} placeholder={cm.sharedDeviceName || 'gander-shared'} onBlur={e => saveBoxUser(box, e.target.value.trim())} /></label>)}
        {!state.boxes.length && <p className="muted">No boxes enrolled yet.</p>}
        <h2>Design boundary</h2>
        <p className="muted">ChanMesh remains the channel/catalog brain. Player configuration happens only for catalog entries you explicitly mark with the TumbleTV-compatible config integration. Credentials are sent only after the installed APK exactly matches the catalog build.</p>
      </div>
    </section>
    <section className="card">
      <div className="cardhead"><div><h2>Config file adapters</h2><p className="muted">These explicit adapters decide which exports are captured, where they are staged, and whether a direct import screen is opened.</p></div><button onClick={newAdapter}>Add adapter</button></div>
      <div className="table adaptertable">
        <div className="tr head"><span>Adapter</span><span>App/folder</span><span>Extensions</span><span>Import</span><span /></div>
        {adapters.map(item => <div className="tr" key={item.id}>
          <span><b>{item.name}</b><small>{item.enabled ? 'enabled' : 'disabled'}</small></span>
          <span>{item.appId}</span><span><small>{item.extensions.join(' ')}</small></span>
          <span><small>{item.importActivity || 'stage only'}</small></span>
          <span className="rowactions"><button onClick={() => editAdapter(item)}>Edit</button><button className="danger ghost" onClick={() => deleteAdapter(item.id)}>Delete</button></span>
        </div>)}
        {!adapters.length && <p className="muted">No adapters configured; automatic config capture is disabled. Manual library uploads remain available.</p>}
      </div>
    </section>
    {adapter && <section className="card">
      <form onSubmit={saveAdapter}>
        <h2>{editingExistingAdapter ? 'Edit config adapter' : 'Add config adapter'}</h2>
        <div className="grid two">
          <div>
            <label>Name<input required value={adapter.name} onChange={e => setAdapter({ ...adapter, name: e.target.value })} /></label>
            <label>Adapter ID<input value={adapter.id} disabled={editingExistingAdapter} onChange={e => setAdapter({ ...adapter, id: e.target.value })} placeholder="derived from name when blank" /></label>
            <label>Library app/folder ID<input required value={adapter.appId} onChange={e => setAdapter({ ...adapter, appId: e.target.value })} placeholder="qlauncher, owntv, misc…" /></label>
            <label>Extensions<input required value={extensionsText} onChange={e => setExtensionsText(e.target.value)} placeholder=".qlbackup, .qltheme" /></label>
            <label className="check"><input type="checkbox" checked={adapter.enabled} onChange={e => setAdapter({ ...adapter, enabled: e.target.checked })} /> Enabled</label>
          </div>
          <div>
            <label>Search directories<textarea value={searchDirsText} onChange={e => setSearchDirsText(e.target.value)} /></label>
            <label>Automation capture directory<input value={adapter.captureDir || ''} onChange={e => setAdapter({ ...adapter, captureDir: e.target.value })} placeholder="/sdcard/Documents/QLauncher" /></label>
            <label>Push/staging directory<input value={adapter.remoteDir || ''} onChange={e => setAdapter({ ...adapter, remoteDir: e.target.value })} placeholder="/sdcard/Download/Gander" /></label>
            <label>Package match<input value={adapter.packageMatch || ''} onChange={e => setAdapter({ ...adapter, packageMatch: e.target.value })} placeholder="required for direct import" /></label>
            <label>Import activity<input value={adapter.importActivity || ''} onChange={e => setAdapter({ ...adapter, importActivity: e.target.value })} placeholder=".settings.backup.ImportActivity" /></label>
            <label>Automation<select value={adapter.automation || ''} onChange={e => setAdapter({ ...adapter, automation: e.target.value })}><option value="">None</option><option value="qlauncher">QLauncher password import</option></select></label>
          </div>
        </div>
        <div className="buttonrow"><button className="primary">Save adapter</button><button type="button" className="ghost" onClick={() => { setAdapter(null); setEditingExistingAdapter(false); }}>Cancel</button></div>
      </form>
    </section>}
  </>;
}

function SecurityPage({ notify }: { notify: (s: string) => void }) {
  const [current, setCurrent] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');
  async function submit(e: FormEvent) {
    e.preventDefault();
    setError('');
    if (password !== confirm) { setError('New passwords do not match.'); return; }
    try {
      await api('/api/auth/password', { current, password });
      setCurrent(''); setPassword(''); setConfirm('');
      notify('Gander password changed; other signed-in browsers were signed out');
    } catch (e) { setError((e as Error).message); }
  }
  return <>
    <section className="hero compact"><div><h1>Security</h1><p>Manage access to this local Gander console.</p></div></section>
    <section className="card narrow">
      <h2>Change console password</h2>
      <p className="muted">Your current browser stays signed in. Other signed-in browsers are invalidated because Gander rotates its session secret when the password changes.</p>
      <form onSubmit={submit}>
        <label>Current password<input autoFocus type="password" value={current} onChange={e => setCurrent(e.target.value)} required /></label>
        <label>New password<input type="password" value={password} onChange={e => setPassword(e.target.value)} minLength={8} required /></label>
        <label>Confirm new password<input type="password" value={confirm} onChange={e => setConfirm(e.target.value)} minLength={8} required /></label>
        {error && <div className="error">{error}</div>}
        <button className="primary">Change password</button>
      </form>
    </section>
  </>;
}

type Build={Package:string;Version:number;Digest:string;Token:string};
function Deploy({state,selected,runOp,notify,initial,missing}:{state:AppState;selected:string;initial:string[];missing?:string[];runOp:(p:string,b:any)=>Promise<void>;notify:(s:string)=>void}){
 const [ids,pick]=useState<string[]>(initial.length?initial:selected?[selected]:[]);
 const [mode,choose]=useState(missing?'apps':'apk');
 const [apps,selectApps]=useState<string[]>(missing||[]);
 const [items,setItems]=useState<ConfigArtifact[]>([]);
 const [index,setIndex]=useState('');
 const [build,setBuild]=useState<Build>();
 const [busy,wait]=useState(false);
 const [stop,setStop]=useState(true);
 const [review,show]=useState(false);
 const [query,search]=useState('');
 const targets=state.boxes.filter(b=>ids.includes(b.id));
 const groups=[...new Set(state.boxes.map(b=>b.group||'Ungrouped'))];
 const config=index===''?undefined:items[Number(index)];
 const catalog=state.catalog.filter(a=>a.enabled);
 const modes={apk:'Upload APK',audit:'Check apps',apps:'Install apps',config:'Send config',player:'Sync Tumble TV'};
 const action=modes[mode as keyof typeof modes];
 const ready=targets.length>0&&targets.every(b=>b.serial)&&(mode==='player'?state.chanmesh?.autoSync:mode==='apk'?!!build:mode==='config'?!!config:apps.length>0);
 const summary=mode==='player'?'Opens Tumble TV and applies each saved ChanMesh mapping. This may interrupt playback.':mode==='apk'?build?.Package+' · version '+build?.Version:mode==='config'?config?.app+' / '+config?.name:catalog.filter(a=>apps.includes(a.id)).map(a=>a.name).join(', ');
 useEffect(()=>{api<ConfigArtifact[]>('/api/configs').then(setItems).catch(e=>notify(e.message))},[]);
 useEffect(()=>()=>{if(build)api('/api/rollout/discard',{token:build.Token}).catch(()=>{})},[build]);
 async function upload(file?:File){
  if(!file||busy)return;
  if(!/\.apk$/i.test(file.name)||file.size>256*1024*1024){notify('Select a standalone APK up to 256 MiB');return}
  wait(true);setBuild(undefined);
  const form=new FormData();form.append('file',file);
  try{setBuild(await apiForm<Build>('/api/rollout/stage',form))}catch(e){notify((e as Error).message)}finally{wait(false)}
 }
 function flip(arr:string[],id:string){return arr.includes(id)?arr.filter(x=>x!==id):[...arr,id]}
 async function launch(){
  if(!ready||busy)return;wait(true);
  try{await runOp('/api/rollout',{mode,revision:state.updatedAt,modified:config?.modified,boxes:targets.map(b=>b.id),apps,app:config?.app,name:config?.name,token:build?.Token,stopOnError:stop})}finally{wait(false);show(false)}
 }
 return <>
 <section className="hero"><div><h1>{review?'Review deployment':'Deploy'}</h1><p>{review?'Only the boxes listed here will be contacted.':'Choose one box, a group or the whole fleet. No changes until you confirm.'}</p></div></section>
 {review?<section className="card narrow"><h2>{action}</h2><p>{summary}</p>
 {mode==='apk'&&<p>Android will check the signature and compatibility. Installing may restart the app. Only install builds you trust.</p>}
 {mode==='config'&&<div className="warning">Configurations can include personal settings or logins. Use only a shareable backup. The adapter may open an import screen or complete the import automatically.</div>}
 {mode==='apps'&&<p>Includes catalog dependencies and configured permission grants. No ChanMesh login changes.</p>}
 <h3>{targets.length} selected · in order</h3>
 {targets.map(b=><p key={b.id}>{b.name||b.model} · {b.id}{mode==='player'&&<small>{b.chanmeshUser?'Individual mapping':state.chanmesh?.sharedDeviceName?'Shared mapping':'Missing mapping'}</small>}</p>)}
 <label className="check"><input type="checkbox" checked={stop} onChange={e=>setStop(e.target.checked)}/>Stop after the first failure</label>
 <div className="buttonrow"><button disabled={busy} onClick={()=>show(false)}>Back</button><button className="primary" disabled={busy||!ready} onClick={launch}>{action} on {targets.length} {targets.length===1?'box':'boxes'}</button></div></section>:
 <section className="grid two">
 <div className="card"><div className="cardhead"><h2>Targets</h2><span className="pill">{targets.length} of {state.boxes.length} selected</span></div>
 <div className="buttonrow"><button onClick={()=>pick(state.boxes.map(b=>b.id))}>All boxes</button><button onClick={()=>pick([])}>Clear</button>
 {groups.map(g=><button key={g} onClick={()=>pick(state.boxes.filter(b=>(b.group||'Ungrouped')===g).map(b=>b.id))}>{g}</button>)}</div>
 <input type="search" placeholder="Find a room, group or model" aria-label="Find boxes" value={query} onChange={e=>search(e.target.value)}/>
 {!state.boxes.length&&<p>Connect a TV from Fleet first.</p>}
 {state.boxes.filter(b=>[b.name,b.model,b.id,b.group].join(' ').toLowerCase().includes(query.toLowerCase())).map(b=><label key={b.id} className="check target"><input type="checkbox" checked={ids.includes(b.id)} onChange={()=>pick(flip(ids,b.id))}/><Monitor size={18}/><span>{b.name||b.model||b.id}<small>{b.group||'Ungrouped'} · {b.id} · {b.abi||'ABI unknown'}</small>{!b.serial&&<small className="danger">Reconnect to save a serial</small>}</span></label>)}
 </div>
 <div className="card"><h2>Action</h2>
 <div className="actions">{Object.entries(modes).map(([k,v])=><button aria-pressed={mode===k} key={k} onClick={()=>choose(k)}>{v}</button>)}</div>
 {mode==='player'?<p>{state.chanmesh?.autoSync?'Uses the existing managed login for each box, falling back to the configured shared mapping. Requires a verified catalog build. Does not create accounts or reset passwords.':'Enable ChanMesh sync in Integrations and check the device mappings first.'}</p>:mode==='apk'?<>
 <label className="drop" onDragOver={e=>e.preventDefault()} onDrop={e=>{e.preventDefault();upload(e.dataTransfer.files[0])}}><UploadCloud size={30}/><b>{busy?'Inspecting…':'Drop an APK or browse'}</b><small>Standalone APK · up to 256 MiB</small><input type="file" accept=".apk" disabled={busy} onChange={e=>{upload(e.target.files?.[0]);e.target.value=''}}/></label>
 {build&&<div className="digest">{summary}<small>SHA-256 · {build.Digest}</small><small>Temporary upload expires after 15 minutes.</small>
 <button disabled={busy} onClick={async()=>{wait(true);try{await api('/api/plans',{Action:'retain',Token:build.Token});setBuild(undefined);notify('Saved to Fleet plans. Nothing installed.')}catch(e){notify((e as Error).message)}finally{wait(false)}}}>Save to APK library</button></div>}</>:mode==='config'?<label>Saved configuration<select value={index} onChange={e=>setIndex(e.target.value)}><option value="">Select a backup</option>{items.map((c,i)=><option key={i} value={i}>{c.app} / {c.name}</option>)}</select></label>:<>
 <p>{mode==='audit'?'Read installed package versions without installing apps.':'Install the selected catalog apps and dependencies. This does not remove other apps.'}</p>
 <div className="buttonrow"><button onClick={()=>selectApps(catalog.filter(a=>a.defaultInstall).map(a=>a.id))}>Catalog defaults</button>{!!state.desiredApps?.length&&<button onClick={()=>selectApps(catalog.filter(a=>state.desiredApps?.includes(a.id)).map(a=>a.id))}>Fleet baseline</button>}<button onClick={()=>selectApps([])}>Clear apps</button></div>
 {catalog.map(a=><label className="check" key={a.id}><input type="checkbox" checked={apps.includes(a.id)} onChange={()=>selectApps(flip(apps,a.id))}/>{a.name}</label>)}</>}
 <hr/><button className="primary" disabled={!ready||busy} onClick={()=>show(true)}>Review deployment · {targets.length}</button>
 </div></section>}</>
}

type FleetJob={PilotKey?:string;Independent?:boolean;ID:string;Title:string;Mode:string;Status:string;Start:string;Until:string;Guard:boolean;Canary:boolean;Targets:{ID:string;State:string;Note:string;Next:string;Attempts:number;Apps:string[]}[]}
type Evidence={ReviewID:string;Job:string;Version:number;Monitoring:boolean;CleanRun:number;LastSample:number;ParserSeenAt?:number;Reader?:string;Totals:{Moving:number;Still:number;Unknown:number;ErrorSamples:number;ErrorWindows:number;CheckedErrors:number;Ready:number;RelayGaps:number;Reconnects:number;Avoided:number;Limits:number;FirstMoving:number;LastMoving:number}}
type Ledger={Profiles:Record<string,string[]>;Builds:Record<string,Build>;Jobs:FleetJob[];Evidence?:Evidence}
function PilotReadings({e,room}:{e:Evidence;room:string}){
 const t=e.Totals
 const flagged=!!e.ParserSeenAt||t.Still+t.ErrorSamples+t.Limits+t.RelayGaps+t.Reconnects>0
 const stamp=(at:number)=>new Date(at*1000).toLocaleString()
 return <section className="playbackCheck" aria-label="Reference playback">
  <div className="storageReview">
   <h3><Activity size={16}/>Reference playback · {room}</h3>
   <strong>{!e.Monitoring?'Monitoring paused':flagged?'Review playback signals':!t.Moving?'No verified video yet':'Video observed'}</strong>
   <small>TumbleTV {e.Version} · Installed checksum required for each sample · Last 7 days of this pilot</small>
   <dl>{[
     ['Moving frames',t.Moving],['Still samples',t.Still],['Unmeasured',t.Unknown],
     ['Error samples',t.ErrorSamples],['Login gap samples',t.RelayGaps],['Reconnects',t.Reconnects],
     ['Retries avoided',t.Avoided],['Retry limits',t.Limits],['Ready after retry',t.Ready],
     ['Recent clean samples',e.CleanRun],['Error clusters',t.CheckedErrors?t.ErrorWindows:t.ErrorSamples?'Not measured':0]
   ].map(([label,n])=><div key={label}><dt>{label}</dt><dd>{n}</dd></div>)}</dl>
   {t.LastMoving>0&&<small>First motion: {stamp(t.FirstMoving)} · Latest: {stamp(t.LastMoving)}</small>}
   {!!e.ParserSeenAt&&<small>Last parser alert observed: {stamp(e.ParserSeenAt)} · {e.Reader||'Reader unidentified'}. This is a five-minute sample, not an exact failure time or diagnosis.</small>}
   {t.ErrorSamples>0&&<small>Five-minute error samples overlap. Grouped {t.CheckedErrors} of {t.ErrorSamples} samples by latest error time, within five seconds. Earlier samples cannot be reconstructed.</small>}
   {e.LastSample>0&&<small>Clean samples require moving video, readable zero error counts, no new reconnect or retry limit, and no observed login gap. More than 90 seconds between checks resets the count. Ready alone does not confirm video.</small>}
   <p>{!e.Monitoring?'Enable history for the reference TV in Box setup.':!t.Moving?'Open the signed player on the reference TV for normal viewing. Idle time, earlier builds and the test app do not count.':flagged?'Inspect the room in Household playback. A pause can look still, error samples overlap and login gaps may involve other rooms.':'Confirm sound, navigation and recovery on the reference TV before approval.'}</p>
   <small>Samples are not uptime. No automatic promotion. <a href="#setup">Open Box setup</a></small>
  </div>
 </section>
}
type MeshCheck={Scoped?:boolean;Clock?:boolean;Watching:boolean;Version:number;Shared?:boolean;Streams?:number;Activity?:string;Checks:Record<string,{At:string;Version:number}>|null}
const toggleId=(items:string[],id:string)=>items.includes(id)?items.filter(x=>x!==id):[...items,id]
function Plans({state,selected,notify,initial}:{state:AppState;selected:string;initial:string[];notify:(msg:string)=>void}){
 const [data,set]=useState<Ledger>({Profiles:{},Builds:{},Jobs:[]})
 const [title,name]=useState(''),[apps,edit]=useState<string[]>([])
 const [profile,choose]=useState(''),[digest,build]=useState('')
 const [ids,pick]=useState<string[]>(initial.length?initial:selected?[selected]:[])
 const [mode,action]=useState('audit'),[start,schedule]=useState(''),[hours,duration]=useState(4)
 const [persist,keep]=useState(true)
 const player=mode==='apk'&&data.Builds[digest]?.Package==='tv.vanilla.live'
 const independent=player&&persist
 const [guard,protect]=useState(true),[pilot,stage]=useState(true)
 const [custom,override]=useState<Record<string,string[]>>({})
 const [busy,wait]=useState(false),[error,fail]=useState('')
 const [status,check]=useState<Record<string,MeshCheck>>({})
 const [tab,selectPage]=useState(()=>planPages[location.hash]||'Schedule')
 function view(next:string){location.hash=Object.keys(planPages).find(k=>planPages[k]===next)||'plans';selectPage(next)}
 useEffect(()=>{const sync=()=>{show(false);selectPage(planPages[location.hash]||'Schedule')};window.addEventListener('hashchange',sync);return()=>window.removeEventListener('hashchange',sync)},[])
 const [review,show]=useState(false)
 const all=state.catalog.filter(a=>a.enabled),base=data.Profiles[profile]||[]
 const [first,chooseFirst]=useState(initial[0]||selected)
 const boxes=state.boxes.filter(b=>ids.includes(b.id)).sort((a,b)=>Number(b.id===first)-Number(a.id===first))
 const names=(list:string[])=>list.map(id=>all.find(a=>a.id===id)?.name||id).join(', ')
 const groups=[...new Set(state.boxes.map(b=>b.group||'Ungrouped'))]
 const ready=boxes.length>0&&boxes.every(b=>b.serial&&(mode==='apk'||(custom[b.id]||base).length))&&(mode==='apk'?!!data.Builds[digest]:!!base.length)
 const date=(v:string)=>new Date(v).toLocaleString()
 const load=async()=>{try{set(await api<Ledger>('/api/plans'));fail('')}catch(e){fail((e as Error).message)}}
 useEffect(()=>{load();const timer=setInterval(()=>{if(!document.hidden&&tab==='History')load()},6000);return()=>clearInterval(timer)},[tab])
 async function post(payload:object){
  if(busy)return;wait(true)
  try{await api('/api/plans',payload);await load();return true}catch(e){fail((e as Error).message);return false}finally{wait(false)}
 }
 function approve(j:FleetJob){
  const e=data.Evidence?.Job===j.ID?data.Evidence:undefined
  const rooms=j.Targets.slice(1).filter(t=>t.State!=='done').map(t=>state.boxes.find(b=>b.id===t.ID)?.name||'Unnamed TV')
  const lines=[j.Title]
  if(e){
   const t=e.Totals
   if(!e.Monitoring)lines.push('Monitoring is paused.')
   if(!t.Moving)lines.push('No verified moving video recorded for this candidate.')
   lines.push('Reconnects: '+t.Reconnects+' · Retry limits: '+t.Limits+' · Error samples: '+t.ErrorSamples,
    'Still samples: '+t.Still+' · Login gap samples: '+t.RelayGaps)
   if(e.ParserSeenAt)lines.push('Parser alert: '+(e.Reader||'Reader unidentified'))
   lines.push('Confirm you checked video, audio, navigation and recovery on the reference TV.')
  }else lines.push('First TV verified?')
  lines.push('Continue to '+rooms.length+' remaining TV(s): '+rooms.join(', ')+'?')
  if(confirm(lines.join('\n')))post({Action:'approve',ID:j.ID,ReviewID:e?.ReviewID})
 }
 async function submit(){
  const at=start?new Date(start):new Date()
  if(isNaN(+at)||+at<Date.now()-60000){fail('Choose a future start or leave it blank for now.');return}
  if(await post({Action:'queue',Independent:independent,Revision:state.updatedAt,Title:profile,Boxes:boxes.map(b=>b.id),Mode:mode,Apps:base,Overrides:custom,Digest:mode==='apk'?digest:'',Guard:independent||(mode!=='audit'&&guard),Canary:pilot&&boxes.length>1&&mode!=='audit',Start:at.toISOString(),Until:new Date(+at+hours*3600000).toISOString()})){
   show(false);view('History');notify('Job saved')
  }
 }
 function checklist(list:string[],save:(next:string[])=>void){
  return <div className="checklist">{all.map(a=><label className="check" key={a.id}><input type="checkbox" checked={list.includes(a.id)} onChange={()=>save(toggleId(list,a.id))}/>{a.name}</label>)}</div>
 }
 return <div className="plans">
 <section className="hero"><div><h1>Fleet plans</h1><p>Save a baseline, check for drift, then roll out to selected rooms.</p></div></section>
 <div className="buttonrow">{['Schedule','Profiles','APK library','History','TV sync'].map(k=><button key={k} aria-pressed={tab===k} onClick={()=>{show(false);view(k);fail('')}}>{k}</button>)}</div>
 {error&&<div className="error" role="alert">{error}</div>}
 {tab==='Profiles'&&<section className="grid two">
 <div className="card"><h2>Golden app profile</h2><p>Reuse an app selection on a replacement TV or across a group. Saving never changes a TV.</p>
 <label>Profile name<input value={title} onChange={e=>name(e.target.value)} placeholder="Standard TV"/></label>
 <div className="buttonrow"><button onClick={()=>edit(all.filter(a=>a.defaultInstall).map(a=>a.id))}>Use defaults</button><button onClick={()=>edit([])}>Clear</button></div>
 {checklist(apps,edit)}
 <button className="primary" disabled={busy||!title.trim()||!apps.length} onClick={async()=>{if(Object.prototype.hasOwnProperty.call(data.Profiles,title.trim())&&!confirm('Replace the existing profile? Scheduled jobs keep their saved selection.'))return;if(await post({Action:'profile',Title:title,Apps:apps})){choose(title.trim());override({});notify('Profile saved')}}}>Save profile</button></div>
 <div className="card"><h2>Saved profiles</h2>{!Object.keys(data.Profiles).length&&<p>No profiles yet.</p>}{Object.entries(data.Profiles).map(([key,list])=><div className="target" key={key}><b>{key}</b><p>{names(list)}</p><div className="buttonrow"><button onClick={()=>{name(key);edit(list)}}>Edit</button><button onClick={()=>{choose(key);override({});action('audit');view('Schedule')}}>Check drift</button><button className="danger" onClick={()=>confirm('Delete this profile?')&&post({Action:'remove-profile',Title:key})}>Delete</button></div></div>)}</div></section>}
 {tab==='APK library'&&<section className="card"><h2>Saved builds</h2><p>In Deploy, drop a trusted APK and choose Save to APK library. A saved file is not installed until a job runs.</p>
 {Object.values(data.Builds).map(b=><div key={b.Digest} className="target"><b>{b.Package} · {b.Version}</b><small>SHA-256 · {b.Digest}</small><div className="buttonrow"><button onClick={()=>{build(b.Digest);action('apk');view('Schedule')}}>Schedule build</button><button className="danger" onClick={()=>confirm('Delete this saved APK?')&&post({Action:'remove-build',Digest:b.Digest})}>Delete</button></div></div>)}</section>}
 {tab==='Schedule'&&!review&&<section className="grid two">
 <div className="card"><h2>Boxes &amp; exceptions</h2><p>{boxes.length} selected. Open a room to customize its apps for this run.</p>
 <div className="buttonrow"><button onClick={()=>pick(state.boxes.map(b=>b.id))}>All boxes</button>{groups.map(g=><button key={g} onClick={()=>pick(state.boxes.filter(b=>(b.group||'Ungrouped')===g).map(b=>b.id))}>{g}</button>)}<button onClick={()=>pick([])}>Clear</button></div>
 {!state.boxes.length&&<p>Connect a box in Fleet first.</p>}
 {state.boxes.map(b=><div key={b.id} className="target"><label className="check"><input type="checkbox" checked={ids.includes(b.id)} onChange={()=>pick(toggleId(ids,b.id))}/><span>{b.name||b.id}<small>{b.id} · {b.serial?b.model||'Saved TV':'Reconnect to save serial'}</small></span></label>
 {mode!=='apk'&&!!base.length&&ids.includes(b.id)&&<details><summary>{custom[b.id]?'Custom app selection':'Use profile or customize'}</summary>{checklist(custom[b.id]||base,next=>override({...custom,[b.id]:next}))}<button onClick={()=>{const n={...custom};delete n[b.id];override(n)}}>Reset to profile</button></details>}</div>)}
 </div><div className="card"><h2>Maintenance window</h2>
 <label>Task<select value={mode} onChange={e=>action(e.target.value)}><option value="audit">Check installed apps</option><option value="apps">Install profile</option><option value="apk">Install saved APK</option></select></label>
 {mode==='apk'?<label>Build<select value={digest} onChange={e=>build(e.target.value)}><option value="">Choose saved build</option>{Object.values(data.Builds).map(b=><option value={b.Digest} key={b.Digest}>{b.Package} · {b.Version} · {b.Digest.slice(0,8)}</option>)}</select></label>:<label>Profile<select value={profile} onChange={e=>{choose(e.target.value);override({})}}><option value="">Choose saved profile</option>{Object.keys(data.Profiles).map(k=><option key={k}>{k}</option>)}</select></label>}
 {mode!=='apk'&&!base.length&&<button onClick={()=>view('Profiles')}>Create a profile</button>}
 <label>Start in your local time · blank for now<input type="datetime-local" value={start} onChange={e=>schedule(e.target.value)}/></label>
 {player&&<label className="check"><input type="checkbox" checked={persist} onChange={e=>keep(e.target.checked)}/>Independent update queue · keep retrying each room until updated or cancelled</label>}
 {!independent&&<label>Retry window<select value={hours} onChange={e=>duration(+e.target.value)}>{[1,2,4,8,12,24,48,72].map(n=><option value={n} key={n}>{n} hours</option>)}</select></label>}
 {mode!=='audit'&&<><label className="check"><input type="checkbox" disabled={independent} checked={independent||guard} onChange={e=>protect(e.target.checked)}/>Wait for confirmed idle ChanMesh playback</label>
 {pilot&&boxes.length>1&&<label>First TV to verify<select value={boxes[0].id} onChange={e=>chooseFirst(e.target.value)}>{boxes.map(b=><option value={b.id} key={b.id}>{b.name||b.id}</option>)}</select></label>}
 <label className="check"><input type="checkbox" checked={pilot} onChange={e=>stage(e.target.checked)}/>Pause after first box for approval</label></>}
 <p>{independent?'Each TV waits for its own idle signal. Offline rooms retry automatically. A failed update pauses only that room after the pilot.':'Offline boxes retry every 15 minutes until the window closes. A hard failure stops the job.'}</p>
 <button className="primary" disabled={!ready||busy} onClick={()=>show(true)}>Review plan</button></div></section>}
 {tab==='Schedule'&&review&&<div className="card narrow"><h2>{mode==='audit'?'Check apps':mode==='apk'?'Install saved APK':'Install app profile'}</h2>
 <p>{start?date(start):'As soon as available'} · {independent?'No expiry':hours+' hours'} · {boxes.length} targets</p>
 {mode==='apk'&&<p>{data.Builds[digest]?.Package} · {data.Builds[digest]?.Version}<small>{digest}</small></p>}
 {mode!=='audit'&&<div className="warning">{independent?'Checks each room separately. TumbleTV must be closed. Low storage may trigger one Android cache trim on Home. No app data is cleared.':guard?'Active or unknown ChanMesh playback delays installation. Other apps are not monitored.':'No playback check. Playback may be interrupted.'} {boxes.length>1&&pilot?'Confirm before continuing after the first box.':'Continues without another approval.'} {mode==='apps'&&'Catalog releases resolve at run time and may include dependencies and permission grants.'}</div>}
 {boxes.map((b,i)=><p key={b.id}>{i+1}. {b.name||b.id} · {b.id}<small>{mode!=='apk'&&names(custom[b.id]||base)}</small></p>)}
 <div className="buttonrow"><button onClick={()=>show(false)}>Back</button><button disabled={!ready||busy} className="primary" onClick={submit}>Confirm and queue</button></div></div>}
 {tab==='History'&&<><p>Scheduled runs persist across restarts. Immediate jobs appear in Operations.</p>
 {!data.Jobs.length&&<div className="card">No scheduled jobs yet.</div>}
 {data.Jobs.map(j=><div key={j.ID} className="card job"><div className="cardhead"><h2>{j.Title} · {j.Mode}</h2><span className={'status '+j.Status}>{j.Status}</span></div>
 <small>{date(j.Start)} · {j.Independent?'Independent queue · no expiry':'Until '+date(j.Until)}</small>
 {data.Evidence?.Job===j.ID&&<PilotReadings e={data.Evidence} room={state.boxes.find(b=>b.id===j.Targets[0]?.ID)?.name||'Reference TV'}/>}
 {j.Targets.map((t,i)=><div key={t.ID} className="target"><b>{state.boxes.find(b=>b.id===t.ID)?.name||t.ID}</b> · {t.State} · {t.Attempts} {t.Attempts===1?'attempt':'attempts'}<small>{t.Note}{t.State==='waiting'&&j.Status==='queued'&&(!j.Canary||i===0)?' · eligible '+date(t.Next):''}</small>
 {j.PilotKey&&j.Status==='queued'&&(!j.Canary||i===0)&&t.State==='waiting'&&t.Attempts>0&&Date.parse(t.Next)>Date.now()&&<button disabled={busy} onClick={()=>post({Action:'retry-pilot',ID:j.ID,Boxes:[t.ID]})}>Retry now</button>}</div>)}
 <div className="buttonrow">{j.Status==='review'&&<button disabled={busy} className="primary" onClick={()=>approve(j)}>Approve remaining boxes</button>}
 {['queued','review'].includes(j.Status)&&<button className="danger" disabled={busy} onClick={()=>confirm('Cancel remaining work? Completed installs stay in place.')&&post({Action:'cancel',ID:j.ID})}>Cancel remaining</button>}</div></div>)}</>}
 {tab==='TV sync'&&<section className="card"><div className="cardhead"><h2>ChanMesh requests</h2><button onClick={async()=>{try{check(await api('/api/plans/status'));fail('')}catch(e){check({});fail((e as Error).message)}}}>Check status</button></div>
 <p>Per login since ChanMesh restarted. A request does not prove a guide appeared on screen. Shared mappings combine TVs.</p>
 {state.boxes.map(b=>{const s=status[b.id];return <div className="target" key={b.id}><b>{b.name||b.id}</b> · {s?'v'+s.Version+' · '+(s.Shared?(s.Watching?'Shared account busy':'Shared account idle'):s.Watching?'Playback active':'Idle'):'Unknown'}<small>{!s?'Not confirmed':s.Shared?'Shared login · room unknown':'Individual login'}</small>{Object.entries(s?.Checks||{}).map(([k,v])=><p key={k}>{k} · v{v.Version} · {date(v.At)} {v.Version!==s.Version?' · refresh needed':''}</p>)}</div>})}</section>}
 </div>
}

function Overview({state,details,open,refreshFleet,reload}:{state:AppState;details:Record<string,FleetDetails>;open:(t:Tab,ids:string[])=>void;refreshFleet:()=>Promise<void>;reload:()=>Promise<void>}){
 const [mesh,setMesh]=useState<Record<string,MeshCheck>>({}),[jobs,setJobs]=useState<FleetJob[]>([])
 const [at,stamp]=useState(0),[pending,wait]=useState(false),[scan,checking]=useState(false)
 const [error,fail]=useState(''),[scanError,scanFail]=useState(''),[search,query]=useState(''),[group,filter]=useState(''),[focus,setFocus]=useState('all')
 const [chosen,pick]=useState<string[]>([]),[expanded,expand]=useState(''),[evidence,show]=useState(false),[meshDown,down]=useState(false)
 const seq=useRef(0)
 const load=useCallback(async()=>{
  const n=++seq.current;wait(true)
  const [m,j]=await Promise.allSettled([api<Record<string,MeshCheck>>('/api/plans/status'),api<Ledger>('/api/plans')])
  if(seq.current!==n)return
  setMesh(m.status==='fulfilled'?m.value:{})
  setJobs(j.status==='fulfilled'?j.value.Jobs||[]:[])
  down(m.status==='rejected')
   fail([m.status==='rejected'?'ChanMesh is not answering, so playback and guide status are unknown.':'',j.status==='rejected'?'Deployment history unavailable.':''].filter(Boolean).join(' '))
  stamp(Date.now());wait(false)
 },[])
 useEffect(()=>{load();const tick=setInterval(()=>{if(!document.hidden)load()},30000);return()=>{seq.current++;clearInterval(tick)}},[load])
 const groups=Array.from(new Set(state.boxes.map(b=>b.group||'Ungrouped')))
 const old=(t?:number)=>!!t&&Date.now()-t>600000
 const age=(t:number)=>!t?'Use Check TVs':Date.now()-t<60000?'Just now':Date.now()-t<3600000?Math.floor((Date.now()-t)/60000)+' min ago':new Date(t).toLocaleString(undefined,{month:'short',day:'numeric',hour:'numeric',minute:'2-digit'})
 const rows=state.boxes.map(b=>{
  const m=mesh[b.id],d=details[b.id]||details[b.address],p=m?.Checks?.Playlist,g=m?.Checks?.Guide
  const current=!!m&&!m.Shared&&p?.Version===m.Version&&g?.Version===m.Version
  const lowSpace=!!d?.online&&d.freeMiB!=null&&d.freeMiB>=0&&d.freeMiB<1024
   const issue=!b.serial?'Inspect this TV':d&&!d.online?'Check connection':lowSpace?'Low storage':!m&&!meshDown?'Link to ChanMesh':''
   const waiting=!issue&&!!m&&!m.Shared&&!current
   return {b,m,d,p,g,current,issue,waiting,name:b.name||b.model||b.id}
 }).filter(({b,name})=>(!group||(b.group||'Ungrouped')===group)&&[name,b.model,b.group].join(' ').toLowerCase().includes(search.trim().toLowerCase()))
 const tabs=[['all','TVs',Monitor],['watch','Playing now',Radio],['current','Up to date',CheckCircle2],['attention','Needs attention',TriangleAlert]] as const
 const attention=rows.filter(r=>r.issue).length,syncing=rows.filter(r=>r.waiting).length,noMesh=rows.length>0&&!rows.some(r=>r.m)
 const matches=(r:typeof rows[number],key:string)=>key==='all'||(key==='watch'?r.m?.Watching&&!r.m.Shared:key==='current'?r.current:!!r.issue)
 const sharedBusy=rows.some(r=>r.m?.Shared&&r.m.Watching)
 const origin=meshOrigin(state.chanmesh?.url)
 const visible=rows.filter(r=>matches(r,focus))
 const ids=chosen.filter(id=>state.boxes.some(b=>b.id===id))
 const allVisible=visible.length>0&&visible.every(r=>ids.includes(r.b.id))
 const queued=jobs.filter(j=>['review','queued','running'].includes(j.Status))
 return <div className="overview">
 <header className="ovhead"><div><h1>Household overview</h1><p className="ovtime"><Clock3 size={14}/>{at?'Updated '+new Date(at).toLocaleTimeString([],{hour:'numeric',minute:'2-digit'})+' · refreshes every 30 seconds':'Reading TV status'}</p></div>
 <div className="buttonrow"><button disabled={pending} onClick={()=>{reload();load()}}><RefreshCw size={16}/>Refresh</button>
 <button className="primary" onClick={()=>open('plans',ids)}><CalendarClock size={16}/>Plan rollout{ids.length?' ('+ids.length+')':''}</button></div></header>
 {(error||scanError)&&<div className="warning" role="status">{error} {scanError} {error.includes('ChanMesh')&&<button onClick={()=>open('integrations',[])}>Check integration</button>}</div>}
 <section className="ovnumbers">{tabs.map(([key,label,Icon])=><button key={key} className={key==='attention'&&!attention?'calm':undefined} aria-pressed={focus===key} title={key==='all'?'Show every TV':'Show only these TVs'} onClick={()=>setFocus(focus===key?'all':key)}>
 <span><Icon size={17}/>{label}</span><b>{(key==='watch'||key==='current')&&noMesh?'–':rows.filter(r=>matches(r,key)).length}</b>
 <small>{key==='all'?groups.length+(groups.length===1?' room group':' room groups'):(key==='watch'||key==='current')&&noMesh?'ChanMesh not reachable':key==='watch'?'Watching right now':key==='current'?(syncing?syncing+' waiting to sync':'Playlist and guide received'):attention?'Select to see which':'Nothing to fix'}</small></button>)}</section>
 {sharedBusy&&<div className="ovinfo">A shared login is playing. Its TVs are excluded from the Playing count because ChanMesh cannot identify the room.</div>}
 <nav className="suite-actions" aria-label="Connected tools">
 {origin&&<><a href={origin+'/#devices'} referrerPolicy="no-referrer"><Monitor size={15}/>Users &amp; devices</a><a href={origin+'/studio.html'} referrerPolicy="no-referrer"><Boxes size={15}/>Guide Studio</a></>}
 <a href="#plans/history"><History size={15}/>Update history</a><a href="#family"><ShieldCheck size={15}/>Friends &amp; Family</a></nav>
 <section className="ovlist">
 <div className="ovtoolbar"><label className="ovsearch"><Search size={16}/><input aria-label="Search rooms" placeholder="Search rooms or models" value={search} onChange={e=>query(e.target.value)}/></label>
 <select aria-label="Room group" value={group} onChange={e=>filter(e.target.value)}><option value="">All groups</option>{groups.map(g=><option key={g}>{g}</option>)}</select>
 {(group||search||focus!=='all')&&<button onClick={()=>{filter('');query('');setFocus('all')}}>Reset</button>}
 <button disabled={scan||!state.boxes.length} onClick={async()=>{checking(true);scanFail('');try{await refreshFleet()}catch{scanFail('TV check failed. Verify pairing and network access.')}finally{checking(false)}}}><Activity size={16}/>{scan?'Checking…':'Check TVs'}</button>
 <button title="Status sources" aria-label="Status sources" aria-expanded={evidence} onClick={()=>show(!evidence)}><Info size={16}/></button></div>
 {evidence&&<div className="ovinfo">{Object.values(mesh).some(m=>m.Scoped)?'Read-only room logins':'ChanMesh account activity'} · Playlist and guide requests. A request confirms delivery, not on-screen rendering. Check TVs reads device details separately. Shared logins cannot identify a specific viewer. Last attempt: {fmtTime(at)}.</div>}
 {ids.length>0&&<div className="ovselection"><b>{ids.length} selected</b><span>{ids.length-visible.filter(r=>ids.includes(r.b.id)).length} outside view</span><button onClick={()=>pick([])}>Clear</button><button onClick={()=>open('deploy',ids)}>Review deployment</button></div>}
 <div className="ovrow ovlabels"><input type="checkbox" aria-label="Select visible rooms" checked={allVisible} disabled={!visible.length} onChange={()=>pick(allVisible?ids.filter(id=>!visible.some(r=>r.b.id===id)):Array.from(new Set([...ids,...visible.map(r=>r.b.id)])))}/><span>Room</span><span>Connection</span><span>Playback</span><span>Guide and playlist</span><span>Status</span><span/></div>
 {!visible.length&&<div className="ovinfo">{state.boxes.length?'No rooms match these filters.':<button onClick={()=>open('fleet',[])}>Add your first TV</button>}</div>}
 {visible.map(({b,d,m,p,g,current,issue,waiting,name})=><article key={b.id}>
 <div className="ovrow"><input type="checkbox" aria-label={'Select '+name} checked={ids.includes(b.id)} onChange={()=>pick(toggleId(ids,b.id))}/>
 <button className="ovroom" aria-expanded={expanded===b.id} onClick={()=>expand(expanded===b.id?'':b.id)}><Monitor size={19}/><span>{name}<small>{b.group||'Ungrouped'} · {b.model||'Model unknown'}</small></span></button>
 <span><i className={'ovdot '+(d?d.online?'good':'bad':'')}/>{d?d.online?(old(d.checkedAt)?'Last seen online':'Online'):(old(d.checkedAt)?'Was offline':'Offline'):'Not checked'}<small>{age(d?.checkedAt||0)}</small>{d?.online&&<small>{d.playerBuild?'TumbleTV '+d.playerBuild:'Build unknown'}</small>}</span>
 <span className={m?.Watching?'ovplay':''}>{!m?'Unknown':m.Shared?'Shared':m.Watching?'Playing':'Idle'}<small>{m?.Clock&&!m.Shared?'Adjusted guide':m?.Activity||(m?.Shared?(m.Watching?'Account busy':'Account idle'):'ChanMesh')}</small></span>
 <span>{m?m.Version?'Edition '+m.Version:'Standard':meshDown?'Unknown':'Not linked'}<small>{current?'Playlist and guide received':m?.Shared?'Shared activity':m?'TV has not fetched it yet':'Not confirmed yet'}</small></span>
 <span className={issue?'ovwarn':waiting||m?.Shared||!m?'ovmuted':'ovplay'} title={issue==='Low storage'&&d?.freeMiB!=null?d.freeMiB+' MiB free':waiting?'Normal after a guide change. The TV picks it up the next time it refreshes.':undefined}>{issue||(waiting?'Waiting to sync':m?.Shared?'Shared login':!m?'Playback unknown':'All good')}</span>
 <button className="ghost" aria-label={'Details for '+name} onClick={()=>expand(expanded===b.id?'':b.id)}><ChevronRight size={16} style={{transform:expanded===b.id?'rotate(90deg)':''}}/></button></div>
 {expanded===b.id&&<div className="ovdetail"><div>Playlist last fetched<small>{p?fmtTime(Date.parse(p.At)):'Not seen yet'}</small></div><div>Guide last fetched<small>{g?fmtTime(Date.parse(g.At)):'Not seen yet'}</small></div><div>System<small>{[b.android&&'Android '+b.android,d?.wifiSignal,d?.storage,d?.foreground].filter(Boolean).join(' · ')||'Check TVs for details'}</small></div>
 <div className="buttonrow"><button onClick={()=>open('fleet',[b.id])}><SlidersHorizontal size={15}/>TV controls</button><button onClick={()=>open('plans',[b.id])}>Plan update</button></div></div>}</article>)}
 </section>
 <section className="ovjobs"><div><h2>Scheduled updates</h2><p>{queued.length?queued.length+(queued.length===1?' plan waiting':' plans waiting'):'Nothing scheduled'}</p></div><button onClick={()=>open('plans',ids)}>Fleet plans <ChevronRight size={15}/></button></section>
 {queued.map(j=><div className="ovinfo" key={j.ID}>{j.Title||j.Mode} · {j.Status} · {j.Targets.filter(t=>t.State==='done').length}/{j.Targets.length} finished · {fmtTime(Date.parse(j.Start))}</div>)}
 </div>
}

function OperationsPage({ operations,siloJobs }: { operations: Operation[];siloJobs:Record<string,{address:string;target:string}> }) {
  const [open, setOpen] = useState(operations[0]?.id || '');
  const logRef = useRef<HTMLPreElement>(null);
  useEffect(() => { if (!open && operations.length) setOpen(operations[0].id); }, [operations, open]);
  const current = operations.find(o => o.id === open) || operations[0];
  useEffect(() => { logRef.current?.scrollTo({ top: logRef.current.scrollHeight }); }, [current?.id, current?.logs.length]);
  return <>
    <section className="hero compact"><div><h1>Operations</h1><p>Every long-running fleet action is auditable here while it runs.</p></div></section>
    {!operations.length ? <section className="card opsempty"><Activity size={22}/><div><h2>Nothing has run since Gander started</h2><p>Installs, inspections, deployments and remote commands show their live progress and full log here. Finished rollouts are kept under Fleet plans.</p></div><a href="#plans/history"><History size={15}/>Update history</a></section> :
    <section className="grid opsgrid">
      <div className="card oplist">{operations.map(op => <button key={op.id} className={cx('oprow', current?.id === op.id && 'selected')} onClick={() => setOpen(op.id)}><b>{op.kind}</b><span className={cx('status', op.status)}>{op.status}</span><small>{fmtTime(op.createdAt)}</small></button>)}{!operations.length && <p className="muted">No operations yet.</p>}</div>
      <div className="card logcard">{current ? <><div className="cardhead"><h2>{current.kind}</h2><span className={cx('status', current.status)}>{current.status}</span></div>{current.error && <div className="error">{current.error}</div>}
        {current.kind.startsWith('fleet-')&&<div aria-live="polite">{(current.logs||[]).filter(l=>/^(DONE|FAILED|SKIPPED) · /.test(l)).map((line,i)=>{const [status,...rest]=line.split(' · ');return <div key={i} className="target"><span className={'status '+(status==='SKIPPED'?'warning':status.toLowerCase())}>{status}</span> {rest.join(' · ')}</div>})}</div>}
        {siloJobs[current.id]&&current.logs?.some(l=>l.includes('Silo approval pending'))&&<SiloApproval key={current.id} {...siloJobs[current.id]} api={api} watchUntil={current.finishedAt?current.finishedAt+300000:0}/>}
        <pre ref={logRef}>{(current.logs||[]).join('\n') || 'Waiting for output…'}</pre></> : <p className="muted">Select an operation.</p>}</div>
    </section>}
  </>;
}
