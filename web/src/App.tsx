import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';

type AuthState = { hasPassword: boolean; signedIn: boolean; canSetup: boolean };
type BoxRecord = {
  id: string; address: string; name?: string; group?: string; notes?: string; model?: string; maker?: string;
  android?: string; sdk?: string; serial?: string; abi?: string; family?: string; desiredApps?: string[]; chanmeshUser?: string; addedAt?: number; lastSeen?: number;
};
type CatalogApp = {
  id: string; name: string; kind: string; repo?: string; directUrl?: string; packageName?: string; assetMatch?: string;
  license?: string; homepage?: string; notes?: string; enabled: boolean; defaultInstall?: boolean; dependsOn?: string[]; prerelease?: boolean;
  replaceMismatch?: boolean; configProtocol?: string; configActivity?: string; setupAutomation?: string;
};
type ConfigAdapter = {
  id: string; name: string; appId: string; enabled: boolean; extensions: string[]; searchDirs: string[];
  captureDir?: string; remoteDir?: string; packageMatch?: string; importActivity?: string; automation?: string;
};
type CatalogStatus = CatalogApp & { version?: string; asset?: string; url?: string; error?: string };
type AppState = { boxes: BoxRecord[]; catalog: CatalogApp[]; desiredApps?: string[]; chanmesh?: ChanMeshSettings; configAdapters?: ConfigAdapter[] };
type ChanMeshSettings = { url?: string; username?: string; password?: string; sharedDeviceName?: string; autoSync?: boolean };
type FleetDetails = {
  ip: string; name?: string; online: boolean; error?: string; model?: string; maker?: string; android?: string; foreground?: string;
  wifiSignal?: string; ipAddress?: string; internetReachable?: boolean; group?: string; abi?: string; checkedAt?: number;
};
type Operation = { id: string; kind: string; status: string; error?: string; createdAt: number; finishedAt?: number; logs: string[] };
type BloatPkg = { package: string; label: string; kind?: string };
type ConfigArtifact = { app: string; name: string; size: number; modified: string };
type Discovered = { name: string; service: string; address: string; ip: string; port: string };

async function api<T = any>(path: string, body?: any): Promise<T> {
  const r = await fetch(path, body === undefined ? {} : {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
  });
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
  ['fleet', 'Fleet'], ['provision', 'Provision'], ['catalog', 'Apps'], ['configs', 'Configs'], ['integrations', 'Integrations'], ['operations', 'Operations'], ['security', 'Security']
] as const;
type Tab = typeof tabs[number][0];

export default function App() {
  const [auth, setAuth] = useState<AuthState | null>(null);
  const [authError, setAuthError] = useState('');
  const [tab, setTab] = useState<Tab>('fleet');
  const [state, setState] = useState<AppState>({ boxes: [], catalog: [] });
  const [details, setDetails] = useState<Record<string, FleetDetails>>({});
  const [selected, setSelected] = useState('');
  const [operations, setOperations] = useState<Operation[]>([]);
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
  useEffect(() => { if (auth && !auth.signedIn) setTab('fleet'); }, [auth]);
  useEffect(() => { window.scrollTo(0, 0); }, [tab]);
  useEffect(() => { if (auth?.signedIn) { loadState(); loadOperations(); } }, [auth?.signedIn, loadState, loadOperations]);
  useEffect(() => {
    if (!auth?.signedIn) return;
    const t = setInterval(loadOperations, 2200);
    return () => clearInterval(t);
  }, [auth?.signedIn, loadOperations]);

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
      <div className="brandmark"><span className="goose">◆</span> Gander</div>
      <div className="tagline">Android TV fleet control</div>
      <nav>{tabs.map(([id, label]) => <button key={id} className={cx('navitem', tab === id && 'active')} onClick={() => setTab(id)}>{label}</button>)}</nav>
      <div className="sidefooter">
        <span>{state.boxes.length} box{state.boxes.length === 1 ? '' : 'es'}</span>
        <button className="link" onClick={async () => { await api('/api/auth/logout', {}); loadAuth(); }}>Sign out</button>
      </div>
    </aside>
    <main>
      {toast && <div className="toast">{toast}</div>}
      {tab === 'fleet' && <FleetPage state={state} details={details} selected={selected} setSelected={setSelected} refreshFleet={refreshFleet} runOp={runOp} loadState={loadState} notify={notify} />}
      {tab === 'provision' && <ProvisionPage state={state} selected={selected} setSelected={setSelected} runOp={runOp} />}
      {tab === 'catalog' && <CatalogPage state={state} selected={selected} runOp={runOp} loadState={loadState} notify={notify} />}
      {tab === 'configs' && <ConfigsPage state={state} selected={selected} runOp={runOp} notify={notify} />}
      {tab === 'integrations' && <IntegrationsPage state={state} loadState={loadState} notify={notify} />}
      {tab === 'operations' && <OperationsPage operations={operations} />}
      {tab === 'security' && <SecurityPage notify={notify} />}
      {selectedBox && tab !== 'operations' && <div className="selectedbar">Selected box: <b>{selectedBox.name || selectedBox.model || selectedBox.id}</b><span>{selectedBox.id}</span></div>}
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
      <div className="brandmark large"><span className="goose">◆</span> Gander</div>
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
  const [shotTick, setShotTick] = useState(Date.now());
  const [discovered, setDiscovered] = useState<Discovered[]>([]);
  const [scanning, setScanning] = useState(false);
  const [pairAddr, setPairAddr] = useState('');
  const [pairCode, setPairCode] = useState('');
  const [connectAddr, setConnectAddr] = useState('');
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
    try {
      await api('/api/boxes/pair', { pair: pairAddr, code: pairCode });
      notify('Paired. Now connect using the wireless debugging address.');
    } catch (e) { notify((e as Error).message); }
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
        <h1>Fleet overview</h1>
        <p>Discover, inspect, control, and maintain every Android TV box from one local control plane.</p>
      </div>
      <div className="stats">
        <div><b>{state.boxes.length}</b><span>boxes</span></div>
        <div><b>{onlineCount || '–'}</b><span>online</span></div>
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
            const d = details[box.id];
            return <div className={cx('boxrow', selected === box.id && 'selected')} key={box.id} onClick={() => setSelected(box.id)}>
              <img src={`/api/boxes/screenshot?box=${encodeURIComponent(box.id)}&t=${shotTick}`} alt="" onError={e => (e.currentTarget.style.visibility = 'hidden')} />
              <div className="boxmeta">
                <b>{box.name || d?.name || box.model || box.id}</b>
                <small>{box.id}</small>
                <div className="pills">
                  {d?.online ? <span className="pill ok">online</span> : d?.error ? <span className="pill bad">offline</span> : <span className="pill">not scanned</span>}
                  {d?.foreground && <span className="pill">{d.foreground}</span>}
                  {d?.wifiSignal && <span className="pill">Wi-Fi {d.wifiSignal}</span>}
                </div>
                <input className="groupinput" defaultValue={box.group || ''} placeholder="group" onClick={e => e.stopPropagation()} onBlur={e => updateBox(box, { group: e.target.value.trim() })} />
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
        <h2>Add a box</h2>
        <div className="steps">
          <div><b>1</b><span>Enable developer options, wireless debugging, and USB debugging (no USB cable needed) on the TV.</span></div>
          <div><b>2</b><span>Open “Pair device with pairing code”, then pair here.</span></div>
          <div><b>3</b><span>Connect using the IP or IP:port shown on the main wireless debugging screen.</span></div>
        </div>
        <label>Pairing popup IP:port<input value={pairAddr} onChange={e => setPairAddr(e.target.value)} placeholder="192.168.1.50:37123" /></label>
        <label>Pairing code<input value={pairCode} onChange={e => setPairCode(e.target.value)} placeholder="123456" /></label>
        <button onClick={pair}>Pair</button>
        <hr />
        <label>Connect address<input value={connectAddr} onChange={e => setConnectAddr(e.target.value)} placeholder="192.168.1.50 or 192.168.1.50:45555" /></label>
        <button className="primary" onClick={() => runOp('/api/boxes/connect', { address: connectAddr })}>Connect + remember</button>
        <div className="cardhead slim"><h3>mDNS discovery</h3><button className="ghost" onClick={discover} disabled={scanning}>{scanning ? 'Scanning…' : 'Scan'}</button></div>
        <div className="discovery">{discovered.map(d => <button key={d.address} onClick={() => setConnectAddr(d.address)}>{d.name}<small>{d.address}</small></button>)}</div>
      </div>
    </section>

    {selected && <section className="card livecontrol">
      <div className="controlscreen">
        <img key={shotTick + selected} src={`/api/boxes/screenshot?box=${encodeURIComponent(selected)}&t=${shotTick}`} alt="box screenshot" onError={e => (e.currentTarget.style.visibility = 'hidden')} />
      </div>
      <div className="controlpanel">
        <div className="cardhead"><h2>Live remote</h2><button className="ghost" onClick={() => setShotTick(Date.now())}>Refresh screen</button></div>
        <p className="muted">{selDetail?.online ? `${selDetail.model || ''} · ${selDetail.foreground || 'foreground unknown'}` : 'Screen refreshes after each key.'}</p>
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

function OperationsPage({ operations }: { operations: Operation[] }) {
  const [open, setOpen] = useState(operations[0]?.id || '');
  const logRef = useRef<HTMLPreElement>(null);
  useEffect(() => { if (!open && operations.length) setOpen(operations[0].id); }, [operations, open]);
  const current = operations.find(o => o.id === open) || operations[0];
  useEffect(() => { logRef.current?.scrollTo({ top: logRef.current.scrollHeight }); }, [current?.id, current?.logs.length]);
  return <>
    <section className="hero compact"><div><h1>Operations</h1><p>Every long-running fleet action is auditable here while it runs.</p></div></section>
    <section className="grid opsgrid">
      <div className="card oplist">{operations.map(op => <button key={op.id} className={cx('oprow', current?.id === op.id && 'selected')} onClick={() => setOpen(op.id)}><b>{op.kind}</b><span className={cx('status', op.status)}>{op.status}</span><small>{fmtTime(op.createdAt)}</small></button>)}{!operations.length && <p className="muted">No operations yet.</p>}</div>
      <div className="card logcard">{current ? <><div className="cardhead"><h2>{current.kind}</h2><span className={cx('status', current.status)}>{current.status}</span></div>{current.error && <div className="error">{current.error}</div>}<pre ref={logRef}>{current.logs.join('\n') || 'Waiting for output…'}</pre></> : <p className="muted">Select an operation.</p>}</div>
    </section>
  </>;
}
