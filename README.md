# Gander

![Gander: Prepare the boxes](docs/assets/suite.svg)

**Gander**  /  [ChanMesh](https://github.com/neilyboy/chanmesh)  /  [TumbleTV](https://github.com/neilyboy/tumbletv)

Manage a room, a group or the household from one LAN console. Pair Android TVs, choose a Home screen, provision services and roll out verified builds.

### QLauncher Home

Set `GANDER_HOME_PILOT` to one saved household TV name (default: `Travel`). Use Box setup first to register the managed launcher and save the initial layout. The designer uses the same Slate controls as Box setup. Save a new appearance-only profile, or compare the draft against saved room layouts. A preview does not read a TV screen or start playback.

Keep the pilot awake on Home with the full row visible. Use the Gander launcher build with the clock-size tag. New designs must pass the pilot before other rooms. Missing apps or a missing local wallpaper (`themes/slate/<scene>-<tone>.mp4` under the data directory) hold deployment. Verify Home checks the visible row and clock without importing. Matching layouts are not reapplied. Applying a changed layout replaces launcher settings; previous saved layouts, not unsaved device changes, are retained under `home-history`. A stopped rollout leaves earlier successful rooms in place. No accounts, app installs, VPN or reboot are part of the designer's apply action.

**New Ubuntu mini server?** [Install Home TV and prepare recovery](UBUNTU.md) with [the single-server installer](deploy/home-tv.sh). It connects Gander, ChanMesh and wg-easy and stages the signed launcher and player. This is for a fresh machine, not an in-place upgrade.

**[Complete setup: server to first TV](HOUSEHOLD.md)** · [Fleet operations](FLEET.md) · [Build a Slate scene](themes/slate/README.md)

Each app can run independently. Use the [Home TV 1.0 release](https://github.com/neilyboy/gander/releases/tag/home-tv-1.0.0) for the tested combination of server and TV builds.

## Set up a household

1. [Start the services](HOUSEHOLD.md#prepare-the-host) on the trusted LAN. Use separate credentials for the controller, relay administrator and players.
2. [Connect Gander](HOUSEHOLD.md#connect-gander) to ChanMesh. Leave the VPN manager off unless a box needs remote access.
3. [Inspect a reference TV](HOUSEHOLD.md#prepare-one-reference-tv). Pair with the temporary code, then connect on the separate debugging port.
4. [Design the Home row](HOUSEHOLD.md#make-home-and-live-tv-match). Switch between QLauncher and TumbleTV previews. Choose installed apps independently of visible tiles.
5. [Deploy and verify](HOUSEHOLD.md#deploy-and-prove-the-result). Check the Home fallback, player, guide, optional Silo approval and any travel tunnel.
6. [Capture the working baseline](HOUSEHOLD.md#repeat-the-setup). Reuse it in another room or schedule a fleet plan. Use [Friends & Family](HOUSEHOLD.md#recipient-handoff) instead for boxes leaving the household.
7. [Review playback](HOUSEHOLD.md#read-the-evidence) and [test upgrades on one TV](HOUSEHOLD.md#test-a-release-before-promoting-it) before wider deployment.

<details>
<summary>Playback history, release policy and cleanup limits</summary>

**Playback and release pilots:** In Box setup, open Household playback and select a room. Monitoring samples an already open player without tuning a channel. A still picture may be a pause. The relay describes the login, not a specific TV; packet timing is unavailable when multiple streams share a login. Recent TumbleTV builds report reconnects, avoided retries, ready transitions and exhausted retries. Ready does not prove visible motion. Gander counts observed events once across overlapping checks, by the hour first observed. Missing or rotated logs can leave gaps. Local history retains up to seven days of hourly counts and 60 recent events per room.

Stable GitHub lookups do not fall back to prereleases. For a TumbleTV candidate, capture a household baseline, check the candidate, and pilot it on the reference TV. Gander verifies identity, saves the previous APK locally, checks the installed checksum and waits for review before updating other rooms. Test Home, guide navigation, playback and recovery on the reference TV first. An archived APK is not a backup of app data, and Android may decline a downgrade.

**Household storage cleanup:** In Box setup, turn on factory cleanup, then choose Remove apps to free space. Review the exact list before deploying or saving a profile. Existing profiles remain disable-only. Removal requires one Android user, verified household identity, idle playback, QLauncher in front and a stock Home fallback. Gander saves package states and writable installers locally, not app data. Removal deletes local data for the selected apps. System originals stay on the device; updates and ordinary apps can release writable space. Operations reports the net change, including unrelated background storage activity. After an interruption, inspect the remaining apps before retrying.

**Fleet rollout edition:** Start with [the deployment checklist](FLEET.md). The Deploy tab supports one TV, multiple groups via individual selection, or all saved TVs. The screenshots farther down show the previous interface.

</details>

Gander pairs with Android TV and Google TV boxes over wireless ADB, shows every box at a glance, disables or removes selected extras, tracks open-source app releases, installs compatible APKs, manages reusable configuration backups, and provides browser-based remote control.

The name is intentional: take a gander at every box without walking into the other room.

[![CI](https://github.com/neilyboy/gander/actions/workflows/ci.yml/badge.svg)](https://github.com/neilyboy/gander/actions/workflows/ci.yml)
[![Docker image](https://github.com/neilyboy/gander/actions/workflows/docker.yml/badge.svg)](https://github.com/neilyboy/gander/actions/workflows/docker.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

![Gander fleet overview](docs/assets/gander-fleet.png)

## Contents

- [Why Gander](#why-gander)
- [Feature tour](#feature-tour)
- [Architecture](#architecture)
- [Quick start](#quick-start)
- [First box onboarding](#first-box-onboarding)
- [Everyday workflows](#everyday-workflows)
- [App catalog and release tracking](#app-catalog-and-release-tracking)
- [Configuration library and adapters](#configuration-library-and-adapters)
- [ChanMesh and player integration](#chanmesh-and-player-integration)
- [Safety model](#safety-model)
- [Privacy and security](#privacy-and-security)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [Roadmap](#roadmap)

## Why Gander

| Problem | Gander's answer |
|---|---|
| A new box needs debloating, launcher selection, apps, and settings | Run one inspected provisioning flow with backups first |
| Several boxes need the same app update | Track the GitHub release once and enforce desired state per box |
| A box dies and needs replacement | Reuse the catalog, config artifacts, and box/group desired state |
| Someone needs help in another room or house | Use live screenshots and browser remote control from the LAN |
| IPTV tools keep becoming coupled together | Keep playlist aggregation, playback, and fleet control independent |

Gander is deliberately **not** an IPTV provider, playlist editor, media server, or player. It is the control plane that keeps boxes reproducible.

## Feature tour

<details open>
<summary><strong>Fleet overview and onboarding</strong></summary>

![Fleet overview](docs/assets/gander-fleet.png)

- Android 11+ wireless-debugging pairing.
- ADB mDNS rediscovery for changing wireless-debugging ports.
- Box names, groups, model/Android/ABI metadata, foreground app, Wi-Fi signal, and screenshot tiles.
- Deep scans only when requested; screenshots do not intentionally wake sleeping TVs.
</details>

<details>
<summary><strong>Reversible debloat and provisioning</strong></summary>

![Provisioning](docs/assets/gander-provision.png)

- Queries the selected box live instead of presenting a static uninstall list.
- Separates third-party apps, curated factory bloat, and nonessential launchable system apps.
- Protects stock Home, Settings, setup/recovery, Play Store, and core Google services.
- Backs up package state first; user-installed apps are backed up as APK artifacts before removal.
- Restores recently removed apps or the original package-state backup where Android permits it.
</details>

<details>
<summary><strong>Open-source app catalog</strong></summary>

![App catalog](docs/assets/gander-apps.png)

- Add apps from the web UI using a GitHub repository or direct APK URL.
- Follow stable releases or prereleases per entry.
- Match assets by name and ABI; learn package names from downloaded APKs.
- Expand dependencies and enforce desired apps manually.
- Keep same-version replacement policy explicit per catalog entry.
</details>

<details>
<summary><strong>Configuration library</strong></summary>

![Config library](docs/assets/gander-configs.png)

- File-manager-style artifact library grouped by app/folder.
- Upload arbitrary files manually even when no capture adapter claims their extension.
- Pull supported exports from a box with timestamped versions.
- Download, delete, stage, or push artifacts back to a selected box.
</details>

<details>
<summary><strong>Optional integrations</strong></summary>

![Integrations](docs/assets/gander-integrations.png)

- ChanMesh is optional; Gander remains useful without it.
- Box-specific device logins can override the shared login when separate policies matter.
- Player configuration is enabled only on catalog entries explicitly marked with a supported protocol.
- Config file adapters are user-editable rather than hidden hardcoded special cases.
</details>

<details>
<summary><strong>Operation audit center</strong></summary>

![Operations](docs/assets/gander-operations.png)

- Long-running work runs as auditable operations.
- Live logs show provisioning, app installation, remote control, and configuration capture/push progress.
- Partial app-install problems are warnings instead of silent success.
</details>

## Architecture

```mermaid
flowchart LR
    Browser[Browser console] --> Gander[Gander server]
    Gander -->|wireless ADB| Boxes[Android TV / Google TV fleet]
    Gander -->|release metadata| GitHub[GitHub releases]
    Gander -->|optional device credential setup| ChanMesh[ChanMesh]
    ChanMesh -->|Xtream/M3U source| Player[TumbleTV or another player]
    Gander -->|explicit config intent| Player
    Gander --> Files[(Encrypted local state\nAPK/cache/config library)]
```

### Repository map

| Path | Responsibility |
|---|---|
| `main.go` | server startup, embedded SPA, shared helpers |
| `adb.go` | platform-tools bootstrap, pairing, connect, mDNS discovery |
| `provision.go` | inspect, backup, debloat, restore, provisioning workflow |
| `home.go` | launcher activation and safe QLauncher Home override logic |
| `fleetops.go` | fleet scans, screenshots, remote input, desired state |
| `catalog.go` | release discovery, asset selection, APK cache/install |
| `chanmesh.go` | optional managed ChanMesh credentials and player configuration |
| `configs.go` | config artifact library and adapter-driven capture/staging/import |
| `qlauncher_auto.go` | validated QLauncher UI automation |
| `auth.go` | first-run password, signed sessions, throttling |
| `state.go` | small embedded JSON state store and seeded public catalog |
| `web/` | React/TypeScript frontend |

## Quick start

### Docker Compose

```yaml
services:
  gander:
    image: ghcr.io/neilyboy/gander:latest
    container_name: gander
    restart: unless-stopped
    network_mode: host
    volumes:
      - gander-data:/data
    environment:
      - GANDER_DATA=/data
      # Optional; increases GitHub release API rate limits:
      # - GITHUB_TOKEN=github_pat_...

volumes:
  gander-data:
```

Host networking is recommended because ADB mDNS discovery and wireless-debugging connections are LAN-oriented. If you prefer port mapping, publish port `8780`, but mDNS discovery may not work inside the container.

Gander uses its own adb server on port `15037` so it does not accidentally talk to an older or incompatible adb server already running on the host's port `5037`. Set `GANDER_ADB_SERVER_PORT` if port `15037` is already in use.

To reuse ADB keys already authorized on your boxes:

```yaml
    volumes:
      - gander-data:/data
      - /path/to/adb-keys:/adb-keys:ro
    environment:
      - ADB_VENDOR_KEYS=/adb-keys/adbkey
```

The container stores generated ADB keys under `/data` so they survive restarts.

### Build and run locally

Requirements: Go 1.22+ and Node.js 20+.

```sh
cd web
npm ci
npm run build
cd ..
go run . --listen 0.0.0.0 --port 8780
```

Open `http://<server>:8780/` from the LAN and create the console password. Runtime state is stored in `~/.config/gander` by default; override it with `--data` or `GANDER_DATA`.

## First box onboarding

1. On the TV, enable developer options.
2. Enable **Wireless debugging** for the initial pairing. If the firmware supports persistent network adb — the Onn Google TV boxes do — also enable **USB debugging** even though no USB cable is attached.
3. Open **Pair device with pairing code**.
4. Enter the popup IP:port and six-digit code in Gander.
5. Close the popup, return to the wireless-debugging screen, and connect using the IP or IP:port shown there.
6. Inspect the box, name it, optionally assign a group, then run a dry-run provision before changing anything.

Wireless debugging uses an ephemeral port. When USB debugging exposes the box's persistent TCP adb port, Gander automatically prefers and remembers that port instead; the Onn boxes commonly use `5555` across reboots. Otherwise Gander can often rediscover the changing wireless-debugging port through ADB mDNS after the initial pair.

## Everyday workflows

### Clean a new box

1. Select the box.
2. Open **Provision**.
3. Review the live safe-to-remove package list.
4. Run a dry run first.
5. Remove only what you recognize.
6. Keep the backup artifacts; they are the rollback path.

### Update one app everywhere

1. Open **Apps**.
2. Confirm the catalog entry points at the correct GitHub repository and asset pattern.
3. Select the desired apps for the fleet or box.
4. Run **Enforce desired apps** on the target boxes.
5. Watch the operation log and verify the installed package/version.

### Stage a configuration file

1. Open **Configs**.
2. Upload the file into the appropriate app/folder.
3. Select the target box.
4. Push the artifact.
5. If an adapter has a proven import activity, Gander opens it; otherwise the file is staged under `/sdcard/Download/Gander` for manual import.

## App catalog and release tracking

The seeded catalog is a shortlist, not an endorsement. It includes open-source launcher/player candidates such as QLauncher, LTvLauncher, Arc Launcher, Lounge, TumbleTV, OwnTV, OpenTV, Tiviate, Tellybox, Jellyfin, and TV File Picker.

Evaluate IPTV players for playback reliability, EPG behavior, backup portability, update cadence, license, and whether they expose a documented automation interface. TumbleTV is included as one open-source option, not as a mandatory default.

GitHub's unauthenticated API rate limit is low. Set `GITHUB_TOKEN` on the server for reliable release checks; it only needs read access to public repositories.

## Configuration library and adapters

Config adapters answer four questions:

| Question | Adapter field |
|---|---|
| Which files belong to this adapter? | `extensions` |
| Where should Gander look on the box? | `searchDirs` |
| Where should pushed files be staged? | `remoteDir` |
| Is there a proven import/automation path? | `packageMatch`, `importActivity`, `automation` |

Adapter paths must be canonical paths under `/sdcard/`. Extensions are matched longest-first, and pulls only use adapters that explicitly scan the directory being read. The QLauncher encrypted export/import path is seeded because it has been validated; other apps should be added only after their import behavior is proven.

## ChanMesh and player integration

ChanMesh can remain the IPTV catalog/playlist brain. Gander's narrower role is to create or reuse a managed device credential, validate it through the player API, and push the resulting Xtream server URL/username/password into supported IPTV players.

Important boundaries:

- This integration is optional and disabled when ChanMesh auto-sync is off.
- Player injection is catalog-driven. The seeded TumbleTV entry uses the `tumbletv-config` protocol and `tv.vanilla.live/.MainActivity` component.
- Gander verifies that the configured activity belongs to the verified package.
- Before credentials are sent, the installed APK hash must exactly match the catalog-managed release.
- Box-facing URLs must be reachable by the TV; localhost is rejected because the box would interpret it as itself.
- Boxes can share one device login or use box-specific usernames for separate ChanMesh policies.

Managed player passwords and the ChanMesh admin password are encrypted at rest in Gander's state file using authenticated encryption. Gander redacts them from API responses.

### Workspace links and last TV check

The Workspace switcher (Ctrl / Cmd + K) can list other self-hosted apps next to Gander and ChanMesh. Set `SUITE_LINKS` to comma-separated `Name=URL` pairs, for example `SUITE_LINKS=Dashboard=http://server.lan/,Renewals=http://server.lan:8010/`. Only `http` and `https` addresses without embedded credentials are shown, and the menu is unchanged when the variable is unset.

Gander saves the result of each **Check TVs** run in its data folder. After a reload or restart the overview shows when each TV was last seen instead of an empty status, without contacting any TV.

## Safety model

| Action | Safety behavior |
|---|---|
| System debloat | Uses per-user removal where possible; system image remains intact |
| User-app removal | Backs up the APK before uninstalling so restore can reinstall it |
| Launcher replacement | Uses QLauncher's accessibility-service override first |
| Stock Home fallback | Requires explicit consent because setup-package ownership can affect Wi-Fi on some boxes |
| Credential injection | Refuses unexpected packages, unsigned/mismatched builds, or cross-package config activities |
| Downloads | Writes catalog downloads atomically so concurrent fleet operations cannot install partial APKs |
| Screenshots | Does not intentionally wake boxes merely to make the dashboard look alive |

## Privacy and security

- No cloud account, telemetry, analytics, or external control service.
- Password setup is local-first; sessions use signed HTTP-only cookies.
- Login attempts are throttled.
- State and secrets stay in the configured data directory.
- HTTP is appropriate only on a trusted LAN or behind your own TLS/reverse-proxy boundary. Use HTTPS when exposing Gander outside a trusted network.
- Keep `/data` private. It contains ADB keys, session-signing material, encrypted integration secrets, APKs, and configuration artifacts.

## Troubleshooting

### Pairing fails with `unknown host service`

This is a local adb-server mismatch, not a bad pairing code. Use a current Gander image; it isolates Gander's adb server from the host adb server and retries once after restarting only Gander's server. Keep the TV pairing popup open while retrying because pairing ports and codes expire quickly.

### A box paired but will not connect

Android often uses a different port for the pairing popup and the main wireless-debugging service. Close the pairing popup, return to the wireless-debugging screen, and use the main IP:port. Gander's mDNS scan can often discover it.

If a box disappears only after reboot, check whether Gander remembered an ephemeral wireless-debugging port. On boxes with persistent network adb, enable **USB debugging** as well as wireless debugging and reconnect using the bare IP or persistent `:5555` address. Current Gander versions automatically prefer that persistent port when the box exposes it.

### GitHub release checks fail

Unauthenticated GitHub API limits are low. Set `GITHUB_TOKEN` in the container/server environment.

### An app refuses to update because of a signature conflict

Android is protecting the existing app data. Gander does not automatically delete the app. Export what you can, uninstall deliberately, reinstall the signed build, then restore supported configuration.

### The stock launcher or Wi-Fi behaves strangely after a launcher change

Do not disable stock setup/Home packages casually. On some Google TV boxes the setup package owns the initial saved Wi-Fi network. Prefer the accessibility-service launcher path and keep the risky fallback opt-in.

## Development

```sh
# Backend
go test ./...
go build ./...

# Frontend
cd web
npm ci
npm run build
```

During frontend development, run Vite with `npm run dev`; it proxies `/api` to `127.0.0.1:8780`.

## Roadmap

- SQLite or another embedded relational store with migrations.
- Golden-box configuration templates and one-pass replacement-box restore.
- Rollout rings and scheduled desired-state repair.
- Additional documented player credential/config protocols beyond the initial TumbleTV-compatible adapter.
- Deeper per-app preference export/restore automation where apps expose a safe interface.
- Live video streaming where ADB/device support permits it.
- Signed server release binaries in addition to the published container image.

## License

MIT. See [LICENSE](LICENSE).
