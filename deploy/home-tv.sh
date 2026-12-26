#!/usr/bin/env bash
# Home TV | Ubuntu Server 24.04 LTS amd64 | fresh host only
set -Eeuo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin:/usr/local/bin
unset DOCKER_HOST DOCKER_CONTEXT COMPOSE_FILE COMPOSE_PROJECT_NAME
ROOT=/opt/home-tv
GANDER=203709a0318dfc4b41b5c1b9e66efbc4cfee0c08
MESH=773a94d2a4905dca0423f87811509f31cb381249
die(){ echo "Home TV: $*" >&2; exit 1; }
usage(){ echo 'sudo bash home-tv.sh [install|check|backup|stop|start|plan|restore] [--lan PRIVATE_IPV4] [--endpoint VPN_DNS_OR_IPV4] [--archive TRUSTED_FILE]'; }
action=install; lan=; endpoint=; archive=
if (($#)) && [[ $1 != --* ]]; then action=$1; shift; fi
while (($#)); do
 case "$1" in
 --lan) lan=$2; shift 2;;
 --endpoint) endpoint=$2; shift 2;;
 --archive) archive=$(realpath -e "$2"); shift 2;;
 --help) usage; exit 0;;
 *) usage; exit 2;;
 esac
done
case $action in install|check|backup|stop|start|plan|restore) ;; *) usage; exit 2;; esac
if [[ $action == restore ]]; then
 [[ -n $archive && -f $archive && -f $archive.sha256 && -z $endpoint ]] || die 'restore requires a trusted backup and its .sha256 sidecar, no endpoint change'
 [[ $(sha256sum <"$archive" | cut -d' ' -f1) == "$(cat "$archive.sha256")" ]] || die 'backup checksum mismatch'
elif [[ -n $archive ]]; then die '--archive is only allowed for restore'; fi
if [[ $action == plan ]]; then
 echo "Ubuntu 24.04 amd64; persistent root: $ROOT; Docker Compose project home-tv"
 echo "Gander $GANDER; ChanMesh $MESH; wg-easy 14; QLauncher gander.2; TumbleTV rc.5"
 echo 'Private IPv4 TCP 8780/9393, loopback TCP 51821, UDP 51820. No router changes.'
 exit
fi
[[ $EUID == 0 ]] || die 'run with sudo'
source /etc/os-release
[[ $ID == ubuntu && $VERSION_ID == 24.04 && $(uname -m) == x86_64 ]] || die 'requires Ubuntu Server 24.04 LTS x86-64'
exec 9>/run/lock/home-tv.lock
flock -n 9 || die 'another operation is running'
dc(){ docker compose --project-name home-tv -f "$ROOT/compose.json" "$@"; }
check(){
 for i in {1..45}; do
  if curl -fsS --noproxy '*' --max-time 3 "http://$lan:9393/healthz" 2>/dev/null | grep -q '"ok"' &&
     curl -fsS --noproxy '*' --max-time 3 "http://$lan:8780/api/auth" 2>/dev/null | grep -q '"hasPassword":true' &&
     curl -fsS --noproxy '*' --max-time 3 http://127.0.0.1:51821/api/session >/dev/null 2>&1; then
   dc exec -T wg-easy wg show wg0 public-key </dev/null >/dev/null || return 1
   dc exec -T gander gander -verify-suite </dev/null || return 1
   echo "Verified Gander http://$lan:8780 and ChanMesh http://$lan:9393, VPN manager, wg0 and both signed APKs."
   return 0
  fi
  sleep 2
 done
 dc ps
 die 'not ready; inspect local service status, do not publish logs'
}
if [[ -e $ROOT || -L $ROOT ]]; then
 [[ $action != restore ]] || die 'restore only on an empty replacement machine'
 [[ ! -L $ROOT && -f $ROOT/ready && -f $ROOT/compose.json ]] || die 'unrecognized or incomplete installation; preserve it and inspect before retrying'
 [[ -z $lan || $lan == "$(cat "$ROOT/lan")" ]] || die 'existing LAN setting differs'
 [[ -z $endpoint || $endpoint == "$(cat "$ROOT/endpoint")" ]] || die 'existing endpoint differs'
 lan=$(cat "$ROOT/lan")
 cd "$ROOT"
 case $action in
 stop) dc stop; exit;;
 backup)
  [[ $(dc ps --status running -q | wc -l) == 3 ]] || die 'start all services before backup'
  install -d -m700 /var/backups/home-tv
  dest="/var/backups/home-tv/$(date -u +%Y%m%dT%H%M%SZ).tar.gz"
  [[ ! -e $dest ]] || die 'backup exists'
  trap 'dc start >/dev/null' EXIT
  dc stop
  tar --numeric-owner -C /opt -czf "$dest.partial" home-tv
  tar -tzf "$dest.partial" >/dev/null
  mv "$dest.partial" "$dest"
  dc start
  trap - EXIT
  sha256sum <"$dest" | cut -d' ' -f1 >"$dest.sha256"
  echo "Private unencrypted backup: $dest"
  ;;
 start|install) dc up -d --no-build --pull never;;
 esac
 check; exit
fi
[[ $action == install || $action == restore ]] || die 'no installation found'
export DEBIAN_FRONTEND=noninteractive
echo '1/5 Preparing Ubuntu and Docker'
apt-get update -qq
apt-get install -y -qq --no-install-recommends ca-certificates curl git iproute2 python3 python3-bcrypt kmod wireguard-tools
if ! command -v docker >/dev/null; then
 apt-get install -y -qq docker.io docker-compose-v2
fi
systemctl enable --now docker
docker compose version >/dev/null || die 'Docker Compose v2 required'
docker info >/dev/null
[[ -z "$(docker ps -aq --filter label=com.docker.compose.project=home-tv)" ]] || die 'Docker project already exists'
modprobe wireguard || [[ -d /sys/module/wireguard ]] || die 'load the WireGuard kernel module first'
if [[ -z $lan ]]; then lan=$(ip -4 route get 1.1.1.1 | awk '{for(i=1;i<NF;i++)if($i=="src"){print $(i+1);exit}}'); fi
if [[ -z $endpoint ]]; then endpoint=$lan; fi
python3 - "$lan" "$endpoint" <<'PY'
import ipaddress as ip,sys,re,json,subprocess,socket,shutil
lan,host=sys.argv[1:]
addr=ip.IPv4Address(lan)
def need(ok,msg):
 if not ok:sys.exit(msg)
need(any(addr in ip.ip_network(n) for n in ['10.0.0.0/8','172.16.0.0/12','192.168.0.0/16']),'Choose a private LAN address')
ifs=json.loads(subprocess.check_output(['ip','-j','-4','addr','show','up']))
nets=[ip.ip_interface(a['local']+'/'+str(a['prefixlen'])) for dev in ifs for a in dev['addr_info']]
need(any(a.ip==addr for a in nets),'LAN IP is not assigned')
need(not any(a.network.overlaps(ip.ip_network('10.87.43.0/24')) for a in nets),'WireGuard subnet overlaps a local interface')
try: ip.IPv4Address(host)
except ValueError:
 need(len(host)<=253 and '.' in host and not host.replace('.','').isdigit() and all(re.fullmatch(r'[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?',x) for x in host.split('.')),'Invalid VPN hostname')
need(shutil.disk_usage('/opt').free>8*1024**3,'Need 8 GiB free in /opt')
for p in [8780,9393,51820,51821,15037]:
 with socket.socket(socket.AF_INET,socket.SOCK_DGRAM if p==51820 else socket.SOCK_STREAM) as s:s.bind(('',p))
PY
work=$(mktemp -d /opt/.home-tv.XXXXXXXX)
trap 'echo "Incomplete staging folder: $work. Keep private." >&2' ERR
cd "$work"
if [[ $action == restore ]]; then
 echo 'Restoring a trusted Home TV archive on a replacement host'
 python3 - "$archive" "$lan" "$GANDER" "$MESH" <<'PY'
import tarfile,sys,pathlib,json
archive,lan,g,c=sys.argv[1:]
def safe(member,path):
 name=pathlib.PurePosixPath(member.name)
 if name.is_absolute() or '..' in name.parts or name.parts[:1]!=('home-tv',) or not (member.isfile() or member.isdir()):
  raise ValueError('unexpected backup entry')
 return member.replace(mode=member.mode & 0o777,uname=None,gname=None)
with tarfile.open(archive,'r:gz') as data:data.extractall(filter=safe,numeric_owner=True)
base=pathlib.Path('home-tv')
if (base/'lan').read_text().strip()!=lan:sys.exit('assign the original reserved LAN address before restore')
svc=json.loads((base/'compose.json').read_text())['services']
if svc['gander']['image']!='home-tv-gander:'+g or svc['chanmesh']['image']!='home-tv-chanmesh:'+c:sys.exit('use the matching installer version')
for f in ['ready','controller/auth.json','controller/state.json','controller/secret.key','access.json']:
 if not (base/f).is_file():sys.exit('backup is incomplete')
PY
 cd home-tv
 docker build -q -t "home-tv-gander:$GANDER" gander
 docker build -q -t "home-tv-chanmesh:$MESH" chanmesh
 docker compose -p home-tv -f compose.json pull wg-easy
 mv -T "$work/home-tv" "$ROOT"
 cd "$ROOT"
 trap - ERR
 dc up -d --no-build --pull never
 check
 exit
fi
echo '2/5 Building pinned server revisions'
for app in gander chanmesh; do
 rev=$GANDER; if [[ $app == chanmesh ]]; then rev=$MESH; fi
 git init -q "$app"
 git -C "$app" fetch -q --depth 1 "https://github.com/neilyboy/$app.git" "$rev"
 (umask 022; git -C "$app" checkout -q --detach FETCH_HEAD)
 if [[ $app == gander ]]; then chmod -R a+rX "$app/themes/slate"; fi
 [[ $(git -C "$app" rev-parse HEAD) == "$rev" ]] || die 'source revision mismatch'
 docker build -q -t "home-tv-$app:$rev" "$app"
done
wgimage=ghcr.io/wg-easy/wg-easy@sha256:5f26407fd2ede54df76d63304ef184576a6c1bb73f934a58a11abdd852fab549
docker pull -q "$wgimage"
echo "VPN image: $wgimage"
echo '3/5 Verifying public player, launcher and Slate wallpaper'
install -d -m755 suite
asset(){
 curl -fsSL --proto '=https' --proto-redir '=https' --retry 3 --max-time 600 "https://github.com/neilyboy/$1/releases/download/$2/$3" -o "suite/$3"
 echo "$4  suite/$3" | sha256sum --check -
 chmod 644 "suite/$3"
}
asset tumbletv v0.2.4-rc.5 TumbleTV-v0.2.4-rc.5.apk 5278bbcc3b68ce654c0ac80e2d980bd9b082c6b24839c11da3b0dec5c7c50f85
asset qlauncher v0.2.0-gander.2 QLauncher-0.2.0-gander.2-universal.apk 5f93aaf4bba98308d887cb459cfc1b9e6280638666d77625eb95349e95af23b9
asset gander slate-wallpapers-1 ridge-dark.mp4 17c7a124c6a8257fb2a58100aed3374d400d185dd773eba5857854888763452f
echo '4/5 Initializing private state and console access'
install -d -m700 -o 10001 -g 10001 controller relay
install -d -m700 wireguard
printf '%s\n' "$lan" >lan
printf '%s\n' "$endpoint" >endpoint
python3 - "$lan" "$endpoint" "$GANDER" "$MESH" "$wgimage" <<'PY'
import secrets,sys,bcrypt,json,subprocess,pathlib
lan,endpoint,g,c,w=sys.argv[1:]
p={k:secrets.token_hex(24) for k in ['Console','Mesh','VPN']}
p['LAN']=lan
pathlib.Path('access.json').write_text(json.dumps(p,indent=2)+'\n')
gimage='home-tv-gander:'+g
subprocess.run(['docker','run','--rm','-i','--network','none','-v',str(pathlib.Path.cwd()/'controller')+':/data',gimage,'-init-suite'],input=json.dumps(p).encode(),check=True)
hashed=bcrypt.hashpw(p['VPN'].encode(),bcrypt.gensalt(rounds=12,prefix=b'2a')).decode().replace('$','$$')
rules=[('-t nat ','POSTROUTING -s 10.87.43.0/24 -o eth0 -j MASQUERADE'),
       ('','INPUT -i wg0 -j DROP'),
       ('','FORWARD -i wg0 -d '+lan+'/32 -p tcp --dport 9393 -j ACCEPT')]
# Only the TV service may be reached on the private LAN. Public IPv4
# destinations remain routable for a deliberately selected full tunnel.
for network in ['10.0.0.0/8','172.16.0.0/12','192.168.0.0/16','169.254.0.0/16','100.64.0.0/10']:
 rules.append(('', 'FORWARD -i wg0 -d '+network+' -j DROP'))
rules.extend([('','FORWARD -i wg0 -j ACCEPT'),('','FORWARD -o wg0 -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT')])
def hooks(up):
 return '; '.join('iptables '+table+('-A ' if up else '-D ')+rule for table,rule in (rules if up else reversed(rules)))+';'
services={
 'gander':dict(image=gimage,network_mode='host',command=['-listen',lan,'-port','8780'],volumes=['./controller:/data','./suite:/suite:ro'],environment=dict(GANDER_SUITE='1',GANDER_ADB_SERVER_PORT='15037')),
 'chanmesh':dict(image='home-tv-chanmesh:'+c,ports=[lan+':9393:8080'],volumes=['./relay:/data'],environment=dict(CHANMESH_ADMIN_PASSWORD=p['Mesh'],GOMEMLIMIT='1536MiB')),
 'wg-easy':dict(image=w,ports=['127.0.0.1:51821:51821/tcp',lan+':51820:51820/udp'],volumes=['./wireguard:/etc/wireguard'],cap_add=['NET_ADMIN'],sysctls={'net.ipv4.ip_forward':'1','net.ipv4.conf.all.src_valid_mark':'1'},environment=dict(WG_HOST=endpoint,WG_DEFAULT_ADDRESS='10.87.43.x',WG_PERSISTENT_KEEPALIVE='25',PASSWORD_HASH=hashed,
 WG_POST_UP=hooks(True),WG_POST_DOWN=hooks(False)))}
for svc in services.values():
 svc.update(restart='unless-stopped',logging={'driver':'local','options':{'max-size':'10m','max-file':'3'}})
pathlib.Path('compose.json').write_text(json.dumps({'services':services},indent=2)+'\n')
PY
chmod 700 "$work"
chmod 600 access.json compose.json lan endpoint
[[ $(stat -c '%a:%u' access.json) == 600:0 && $(stat -c '%a:%u' compose.json) == 600:0 ]] || die 'private file permissions not enforced'
install -d -m700 -o 10001 -g 10001 controller/themes controller/themes/slate
install -m600 -o 10001 -g 10001 suite/ridge-dark.mp4 controller/themes/slate/
docker compose -p home-tv -f compose.json config -q
touch ready
mv -T "$work" "$ROOT"
trap - ERR
cd "$ROOT"
echo '5/5 Starting and testing the integrations'
dc up -d --no-build --pull never
check
echo 'First login: sudo cat /opt/home-tv/access.json (private terminal only). Console = Gander, Mesh = ChanMesh admin, VPN = local wg-easy.'
if [[ $endpoint == "$lan" ]]; then echo 'VPN endpoint is LAN-only. Configure a reachable endpoint before provisioning offsite TVs.'; fi
