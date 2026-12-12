# Gander

Gander is a self-hosted, local-first control plane for Android TV and Google TV boxes. It pairs with boxes over wireless ADB, shows the fleet at a glance, reversibly removes factory bloat, tracks open-source app releases, installs APKs, manages reusable configuration backups, and provides browser-based remote control.

The name is intentional: take a gander at every box without walking into the other room.

## Principles

- **Local-first:** no cloud account, no telemetry, no required external service.
- **FOSS catalog:** curated default entries are free and open-source. Paid unlocks, subscription apps, piracy sources, and grey-market IPTV services are out of scope.
- **Safe provisioning:** backups happen before debloat; system removal is per-user and reversible where Android permits it; stock Home, Settings, and setup recovery are protected.
- **Separation of concerns:** Gander manages boxes, apps, and configuration. IPTV aggregation/catalog cleanup belongs in tools such as ChanMesh; playback belongs in apps such as TumbleTV, OwnTV, or OpenTV.
- **Honest automation:** Gander only silently imports settings where an app exposes a proven import mechanism. Otherwise it stages files and tells you what still requires confirmation on the TV.

## Current feature set

- Android 11+ wireless-debugging pairing and ADB mDNS rediscovery.
- Fleet inventory with groups, deep scans, foreground app, model/Android/ABI, Wi-Fi signal, and screenshot tiles.
- Browser remote control: D-pad, OK, Back, Home, Menu, Play/Pause, text input, wake, sleep, reboot, launch, and restart.
- Reversible debloat using a curated package profile, with package-list backup and restore.
- Dynamic app catalog editable from the web UI:
  - GitHub repository or direct APK URL;
  - latest-release and prerelease fallback;
  - APK asset matching and ABI-aware selection;
  - package-name learning from downloaded APKs;
  - dependency expansion;
  - manual desired-state enforcement.
- Seeded open-source launcher/player candidates including QLauncher, LTvLauncher, Arc Launcher, Lounge, TumbleTV, OwnTV, OpenTV, Tiviate, Tellybox, Jellyfin, and TV File Picker.
- Config artifact library with upload/download/delete, explicit user-editable capture/staging/import adapters, generic staging to `/sdcard/Download/Gander`, and a proven automated QLauncher encrypted export/import path.
- Optional ChanMesh integration that can create or rotate device credentials, validate them, and inject the Xtream source only into catalog players explicitly configured with a supported config protocol.
- Operation log center for long-running provisioning, installation, remote-control, and config jobs.
- Embedded React UI served by one Go binary.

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
      # Optional, increases GitHub release API rate limits:
      # - GITHUB_TOKEN=github_pat_...

volumes:
  gander-data:
```

Host networking is recommended because ADB mDNS discovery and wireless-debugging connections are LAN-oriented. If you prefer port mapping, publish port `8780` and understand that mDNS discovery may not work inside the container.

The container stores generated ADB keys under `/data` so they survive restarts. To reuse keys already authorized on your boxes, mount them read-only and point adb at them, ensuring the container user can read the private key:

```yaml
    volumes:
      - gander-data:/data
      - /path/to/adb-keys:/adb-keys:ro
    environment:
      - ADB_VENDOR_KEYS=/adb-keys/adbkey
```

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

## Pairing a box

1. On the TV, enable developer options.
2. Enable **Wireless debugging**.
3. Open **Pair device with pairing code**.
4. Enter the popup IP:port and six-digit code in Gander.
5. Close the popup, return to the wireless-debugging screen, and connect using the IP or IP:port shown there. Gander can often rediscover the changing port through ADB mDNS.

## Debloat safety model

Gander uses `pm uninstall -k --user 0` for protected system packages where possible, leaving the system image intact and allowing restoration through `cmd package install-existing --user 0`. It writes a package-list backup before provisioning.

The stock launcher, Settings, and setup recovery packages are deliberately protected. The seeded QLauncher catalog entry uses its accessibility-service Home override first, because disabling Google setup/Home packages can delete a setup-package-owned Wi-Fi network on some Google TV boxes. That automation is visible and editable on the catalog entry; the riskier stock-Home fallback requires explicit consent in the UI.

## App catalog notes

The seeded catalog is a shortlist, not an endorsement. Evaluate IPTV players for playback reliability, EPG behavior, backup portability, update cadence, license, and how well they expose automation interfaces. TumbleTV is included as one open-source option among several rather than as a mandatory default.

GitHub's unauthenticated API rate limit is low. Set `GITHUB_TOKEN` on the server for reliable release checks. The token only needs read access to public repositories.

## ChanMesh boundary

ChanMesh can remain the IPTV catalog/playlist brain. Gander's role is narrower: create or reuse a managed device credential, validate it through the player API, and push the resulting Xtream server URL/username/password into supported IPTV players. Box-facing URLs must be LAN or otherwise box-reachable addresses; localhost is rejected because the box would interpret it as itself.

Player injection is explicit and catalog-driven. The seeded TumbleTV entry uses the `tumbletv-config` protocol and the `tv.vanilla.live/.MainActivity` component; turning that protocol off on the catalog entry disables injection without removing either app. When injection runs, Gander first verifies that the installed APK hash exactly matches the catalog-managed build so credentials are not sent to an unexpected binary. Additional players should only use a config protocol after that interface is documented or empirically proven.

By default boxes share `gander-shared`, matching a single-household trust model. The Integrations page can assign a box-specific username when a ChanMesh device needs its own category, adult-content, playback, or revocation policy. Managed player passwords are encrypted in Gander's state file using the same authenticated-encryption pattern as the ChanMesh admin password.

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

## Repository layout

- `main.go` — server startup, embedded SPA, shared helpers
- `adb.go` — platform-tools bootstrap, pairing, connect, mDNS discovery
- `provision.go` — inspect, backup, debloat, restore, provisioning workflow
- `home.go` — launcher activation and safe QLauncher Home override logic
- `fleetops.go` — fleet scans, screenshots, remote input, desired state
- `catalog.go` — release discovery, asset selection, APK cache/install
- `chanmesh.go` — managed ChanMesh device credentials and catalog-driven player configuration injection
- `configs.go` — config artifact library and adapter-driven capture/staging/import workflows
- `qlauncher_auto.go` — validated QLauncher UI automation
- `auth.go` — first-run password, signed sessions, throttling
- `state.go` — small embedded JSON state store and seeded public catalog
- `web/` — React/TypeScript frontend

## Roadmap

- SQLite or another embedded relational store with migrations.
- Golden-box configuration templates and one-pass replacement-box restore.
- Rollout rings and scheduled desired-state repair.
- Additional documented player credential/config protocols beyond the initial TumbleTV-compatible adapter.
- Live video streaming where ADB/device support permits it.
- Signed release binaries and image publishing.

## License

MIT. See [LICENSE](LICENSE).
