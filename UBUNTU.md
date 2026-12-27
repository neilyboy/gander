# Home TV | Ubuntu Server installation and recovery

Home TV 1.0 Gold • Ubuntu Server 24.04 LTS • x86-64

Home TV 1.0 pairs TumbleTV 0.2.4 with ChanMesh transport recovery. When a managed live transport stream has a qualifying parser failure, the player can request a fresh packet boundary without replacing the stream for other viewers. Gander records the most recent recognized parser category, not raw logs. It checks the reviewed warnings and target identities before approving a wider rollout.

**Already running an earlier release candidate?** Keep the original installer with its backups. Gold is for new installations, not an in-place upgrade. Running install against an existing complete suite reuses its images. Restore checks the source versions, so use the installer that produced your archive.

This stable release uses the same signed player as RC7. No reinstall is needed on those TVs. ChanMesh 1.0 stores the normalized movie and series catalog in encrypted pages. The first startup without a cache can refresh catalogs; subsequent restarts honor the saved refresh deadlines. The server installer builds Gander and ChanMesh from fixed source commits, installs a pinned wg-easy 14 image, caches the signed household TumbleTV 0.2.4 and QLauncher Gander 2 APKs, and preloads Slate Ridge dark. Android apps run on TVs, not on Ubuntu. A blank installation contains no provider, playlist, personal login, signing key, VPN client or enrolled TV.

## Before you format anything

Use a **new or spare server**. The installer does not install Ubuntu, partition disks, copy your old services or recover deleted data. A clean installation and a migration are different jobs. Never format the only working host or its only backup. Existing standalone Gander, ChanMesh and WireGuard projects need their own consistent private backup and a rehearsed migration. The restore command accepts only matching Home TV archives, not unrelated Docker volumes.

1. Install Ubuntu Server 24.04 LTS amd64 with networking, a sudo user and optionally OpenSSH. Use a wired private LAN. Reserve one IPv4 address in the router. A practical starting point is four CPU cores, 8 GB RAM and a 64 GB SSD; leave substantially more room for large catalogs, guides, media caches and backups. These are planning suggestions, not measured minimums.
2. Keep this on a trusted network. Use a dedicated host, not one with another controller, VPN manager or IPTV relay. Docker must be allowed to create bridge networks. The installer checks the private LAN address, TCP ports 8780, 9393, 51821 and 15037, UDP 51820, and local overlap with 10.87.43.0/24. Check routed networks separately. No router or firewall settings are opened by the script outside Docker's own networking.
3. Decide whether Travel will ever be used away. For offsite use, have your public VPN hostname or reachable IPv4 ready before installing. A hostname is not a URL: no scheme, path or port. This does not set up DNS or solve carrier-grade NAT.
4. Copy home-tv.sh and SHA256SUMS to the server. Keep the exact installer for restore. Do not pipe an unreviewed download into sudo.

## Install

From the extracted release directory:

```bash
sha256sum -c SHA256SUMS
bash home-tv.sh plan
sudo bash home-tv.sh install
```

The default auto-selects the private IPv4 of the default route and makes the VPN endpoint LAN-only. To prepare for offsite use instead, replace the examples and run this **in place of** the last command:

```bash
sudo bash home-tv.sh install --lan 192.168.50.10 --endpoint vpn.example.net
```

The script installs prerequisites, Docker Engine and Compose v2 if Docker is absent, loads WireGuard, verifies downloaded assets, and initializes both encrypted Gander integrations before publishing the consoles. It contacts Ubuntu repositories, public GitHub projects and image/build registries, not IPTV providers. It does not add a user to the Docker group. Existing Docker installations require a working Compose v2 plugin.

All persistent state is under /opt/home-tv. Containers restart unless stopped. Running install again uses the existing configuration and local images, not a factory reset or a version upgrade. A mismatched address, endpoint or incomplete target stops the command. A failed build may leave a private /opt/.home-tv.* staging directory; inspect locally and never upload it. For an intermittent network failure, retry the same command after restoring connectivity. Do not delete an existing installation to silence an error.

## Sign in privately

```bash
sudo bash home-tv.sh check
sudo cat /opt/home-tv/access.json
```

The second command displays credentials. Use only a private terminal. Never paste this output into a ticket, screenshot or repository. Store the three initial passwords separately. The file is a bootstrap record, not a live password manager; it is not rewritten by password changes.

| Service | Where | Sign-in and role |
|---|---|---|
| Gander | http://SERVER-LAN-IP:8780 | Console password. Pair, configure and maintain TVs. |
| ChanMesh | http://SERVER-LAN-IP:9393 | Username admin, Mesh password. Guide, users and playback. |
| wg-easy 14 | http://127.0.0.1:51821 on the server | VPN password. One revocable peer per remote TV. |
| Android debugging | Local server port 15037 | Internal Gander use; do not forward. |

Replace SERVER-LAN-IP with the reserved address. For wg-easy from a workstation use `ssh -N -L 51821:127.0.0.1:51821 your-user@SERVER-LAN-IP` and open loopback port 51821 on the workstation. Only the WireGuard UDP port 51820 should ever be forwarded for travel. Never forward Gander, ChanMesh, wg-easy HTTP or Android debugging. The consoles use HTTP; keep management on trusted networks or access over a protected tunnel. LAN binding alone is not a firewall. The suite uses the v14 API, not wg-easy v15. Do not change that major version without a compatible Gander migration.

## From zero to a working TV

1. In **ChanMesh → Providers**, add an authorized account or playlist and guide. Set conservative simultaneous-use limits. Review the new groups, match uncertain stations manually, and keep unmatched listings available. Check the guide as well as the channel catalog. Do not run a second relay against the same accounts during a migration.
2. Open **Gander → Integrations**. ChanMesh sign-in and the local VPN manager are preconfigured. The shared device name is household. Gander creates the separate non-admin login during the first successful provisioning. Leave the box username blank to reuse it; do not pre-create an unlinked login of the same name. Review device limits, category visibility, adult controls, permissions and guide publication in ChanMesh before normal use.
3. Complete Android TV onboarding, network setup and debugging authorization. In **Box setup** pair with the temporary code when necessary, then use the separate connect port. Inspect the intended TV and confirm its identity. Keep Play Protect enabled. Do not try to clone another TV's Android identity or VPN client.
4. Choose **Home** and **Live TV**. Use the included builds with preview updates off. Select Ridge, Slate dark, circle, small, names on and clock left for the standard layout. The launcher uses 24sp. Gander sends scene, tone, shape, size, clock side and accent to TumbleTV. Names are a launcher option. The player uses matching artwork, not the launcher's moving video. Other scenes download on first use.
5. Leave VPN off for ordinary home boxes. Enable it for Travel only after setting the intended endpoint. Use the home-only route for the TV relay. The supplied VPN forwarding policy allows TCP 9393 to this server and blocks other private LAN destinations; full-tunnel mode also routes public IPv4 traffic. Private Silo servers and additional private services require a deliberate additional network policy, not just a client route. Silo, YouTube and other tile or install-only apps are optional. No third-party media subscription or Silo server is included.
6. Deploy to one reference TV. Accept legitimate Android prompts on the TV. Confirm the launcher opens after reboot, the clock and row look right, and Live TV retains the scene after reopening. Verify the guide and normal playback with an authorized source. Check the saved setup and finish report before cleanup. Do not remove stock fallback packages.
7. Capture the working household baseline and use **Fleet plans** for eligible devices. Review and promote one pilot before the rest. Treat rooms that need different apps as explicit exceptions. Do not copy household credentials onto recipient devices; use **Friends & Family** with the recipient's own choices.
8. Test Travel away from the LAN, including a new handshake and ordinary video playback. A local tunnel test cannot prove the router, public DNS or cellular path. Revoke a lost TV's peer and its individual device login; rotating a shared login affects every room using it.

The companion [full household guide](https://github.com/neilyboy/gander/blob/feat/unified-fleet/HOUSEHOLD.md) covers Studio, app choices, playback evidence and staged changes. Skip its manual server installation if you used this script.

## Routine operations

```bash
sudo bash home-tv.sh check
sudo bash home-tv.sh stop
sudo bash home-tv.sh start
sudo bash home-tv.sh backup
```

Run one command at a time as needed. Stop interrupts viewing. Check tests Gander initialization, the ChanMesh administrator connection, wg-easy sign-in, wg0 and signed APK integrity. It does not stream or verify real TV playback. A failed password check after rotation means the matching integration may need to be updated. For service status use `sudo docker compose -p home-tv -f /opt/home-tv/compose.json ps`. Do not post Compose configuration, raw logs or inspection output publicly.

**Backup** requires all three services running. It stops them, archives the complete tree including state, keys, build inputs and APKs, verifies the archive listing, restarts services and writes a .sha256 sidecar in /var/backups/home-tv. Allow for downtime and enough free space. The archive contains powerful credentials and is **not encrypted**. Move both files and the matching installer to protected encrypted storage off the server. A checksum detects corruption, not malicious replacement. No scheduled backup or offsite copy is implied.

## Replacement-server recovery

1. Keep the old server intact and offline. Never operate two copies of the same VPN identity, controller or provider accounts. Prepare another Ubuntu 24.04 amd64 server with the original LAN address. Have network access for Docker images and build dependencies.
2. Copy the matching installer, trusted archive and its adjacent .sha256 file onto the new server. Do not run install first. Restore only your own verified archive: it contains executable build inputs and Docker configuration.
3. Substitute the actual archive name below. The destination must be empty. Restore refuses to overwrite /opt/home-tv.

```bash
sudo bash home-tv.sh restore --archive /secure/home-tv-backup.tar.gz
sudo bash home-tv.sh check
```

4. Confirm both consoles, guide, enrolled boxes, VPN public identity and one real TV before retiring the old host. If recovery fails, keep the restored host offline before returning the old one to service. This procedure is not a migration tool for pre-suite deployments.

## Release boundaries

The initial household pair is intentionally fixed, not the newest release found online. The suite does not silently promote future candidates. Do not call a build stable based on a server health check. A replacement-host rehearsal verifies server recovery, not offsite service, recipient handoff or hardware playback.

- [Gander controller source](https://github.com/neilyboy/gander/tree/9aef7216b681c4fcd8dbe232649bc380f7f482f5)
- [ChanMesh relay source](https://github.com/neilyboy/chanmesh/tree/9b4b7ba3cdfb4d56a571eade246a53895d7695c2)
- [TumbleTV signed 0.2.4](https://github.com/neilyboy/tumbletv/releases/tag/v0.2.4)
- [QLauncher Gander 2](https://github.com/neilyboy/qlauncher/releases/tag/v0.2.0-gander.2)
- [Slate wallpaper assets](https://github.com/neilyboy/gander/releases/tag/slate-wallpapers-1)
- [wg-easy v14 configuration](https://github.com/wg-easy/wg-easy/blob/v14/src/config.js)
