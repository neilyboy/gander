# Home TV: from a blank server to a working household

![Gander, ChanMesh and TumbleTV](docs/assets/suite.svg)

**[Gander](README.md)** prepares Android TV boxes. **[ChanMesh](https://github.com/neilyboy/chanmesh/tree/feat/operations-console)** decides what each login can see and relays playback. **[TumbleTV](https://github.com/neilyboy/tumbletv/tree/feat/gander-look)** displays the guide and plays video. QLauncher supplies Android Home. You can use any one product without installing the other two.

This guide covers the integration branches. They are not necessarily in the default branches, stable APKs or latest container images. Use a spare reference TV before adopting them. The commands below are for **new installations** on a trusted Linux LAN, not replacements for an existing Compose project.

## Choose your path

| I want to… | Start here |
|---|---|
| Build the full system | [Prepare the host](#prepare-the-host) |
| Use my existing ChanMesh server | [Connect Gander](#connect-gander) |
| Use only a player | [TumbleTV source setup](https://github.com/neilyboy/tumbletv/tree/feat/gander-look#connect-a-source) |
| Match another room or change just one app | [Repeat the setup](#repeat-the-setup) |
| Prepare a box for someone else | [Recipient handoff](#recipient-handoff) |
| Investigate a freeze | [Read the evidence](#read-the-evidence) |
| Change a provider without losing content | [Maintain the lineup](#maintain-the-lineup) |

## Understand the three paths

```mermaid
flowchart LR
  Admin[LAN browser] --> G[Gander]
  Admin --> C[ChanMesh]
  G -->|ADB: install and configure| H[QLauncher Home]
  G -->|ADB: login and scene| T[TumbleTV]
  G -->|Manage logins and read status| C
  H -->|Open Live TV| T
  T -->|Device login: guide and playback| C
  C -->|Metadata and requested media| P[Authorized sources]
```

The TV needs a network route to ChanMesh, not to the providers. Gander is not in the video path. Closing the dashboard does not stop playback. Taking ChanMesh offline interrupts its streams. A shared login does not collapse different channels into one provider connection.

## Prepare the host

**Fresh Ubuntu Server 24.04 amd64:** Use the [Home TV installer and recovery guide](UBUNTU.md) instead of the manual container steps. Resume here at [Build a small first guide](#build-a-small-first-guide). Do not manually create the shared household login or start another controller when using the installer.

1. Use a Linux host with Docker Engine, Compose v2 and Git. Reserve a stable LAN address. Confirm that the controller can reach the TV network and that TVs can reach the ChanMesh address. Do not forward the consoles or ADB ports through your router.
2. Decide which services belong on each device. A basic household box needs Home and Live TV. Silo, YouTube, other apps and a VPN are independent choices. Use only sources and sharing arrangements you are authorized to use.
3. For an existing system, **stop here before deploying**. Record the original Compose project, image, ports, mounts, file ownership and environment overrides. Back up the complete private volumes consistently, including keys. Do not run two controllers on one data directory or two live relays against the same accounts.
4. For a new host, check out both server applications. The player normally comes from a signed APK, not a third server.

```bash
git clone --branch feat/operations-console https://github.com/neilyboy/chanmesh.git
git clone --branch feat/unified-fleet https://github.com/neilyboy/gander.git
docker compose version
```

### Start ChanMesh

1. In a Bash terminal, enter the server directory. Choose a strong, unique admin password of at least 12 characters. The prompt avoids writing the value to shell history. Store it privately for subsequent Compose operations.

```bash
cd chanmesh
read -rsp 'New ChanMesh admin password: ' CHANMESH_ADMIN_PASSWORD; echo
export CHANMESH_ADMIN_PASSWORD
read -rp 'Server LAN IPv4 address: ' CHANMESH_BIND
export CHANMESH_BIND
docker compose up -d --build
docker compose ps
curl -fsS "http://$CHANMESH_BIND:8080/healthz"
cd ..
```

2. On the trusted LAN, open `http://SERVER-LAN-IP:8080` using the address you entered. Sign in as `admin`. Without a bind override, Compose listens only on loopback. A TV's localhost is the TV itself. Restrict host access with firewall rules and use a secure tunnel or TLS outside a trusted network.
3. Keep the admin password separate from TV logins. After a password change in Settings, the saved password takes precedence. Back up both SQLite data and its adjacent key, not just the database.

### Build a small first guide

1. In **Providers**, add one permitted Xtream account or M3U playlist. Add XMLTV if applicable. Set the provider limit below the account maximum if other clients also use that subscription. Do not repeatedly refresh or open sample streams to rank feeds.
2. Check the catalog and guide results separately. In **Guide inbox**, inspect the original groups. Route a few groups into categories such as News and Movies. Check **Review queue** for language exceptions. Marking a group reviewed does not resolve those decisions.
3. In **Channels**, compare guide IDs, regions, time shifts and Now/Next before merging. Split incorrect matches. In **Locals**, set a market or override a poor ZIP suggestion. Leave questionable entries available for later review.
4. In **Users & devices**, create a limited test login. Choose visible categories, adult access, VOD access, expiry and stream limits deliberately. Keep the login private. A shared household login is convenient; separate logins provide room-level controls and revocation.
5. Open integrated **Guide Studio**. Explore **Directory**, organize **My guide** and review **Set aside**. Save the draft. Use **Review & publish** for one login first. Reload that player's lineup and check the result on the TV. A request in the server history proves retrieval, not correct rendering.

**Checkpoint:** you have a reachable server, at least one permitted channel and a non-admin login. Additional providers and sports routing can wait until the first room works.

## Connect Gander

1. From the parent directory start the controller. The included Compose file uses host networking and a persistent volume. Restrict access to trusted administrators before starting it.

```bash
cd gander
docker compose up -d --build
docker compose ps
```

2. Open `http://SERVER-LAN-IP:8780` and set the first-run console password. Use a different password from ChanMesh. Gander's private ADB server normally uses port 15037. Do not publish that port.
3. Open **Integrations**. Enable ChanMesh management, enter the server and administrative connection details in the private console, and save. Use a player address reachable from the TV. Do not put an admin credential into TumbleTV.
4. If using travel devices, configure the supported VPN manager under Integrations. Keep its management address private. Skip this step for LAN-only boxes. Review the app catalog and enable only trusted packages and repositories.

## Prepare one reference TV

1. Finish Android setup, connect to the trusted network and install required system updates. Enable developer options and debugging using the device's settings. Keep Play Protect enabled. Accept only the expected controller's authorization prompts.
2. In **Box setup**, choose **A box that is not in the fleet yet**. If pairing is required, use the temporary pairing IP, port and code with **Pair only**. Close that popup and use the separate connect address shown on the debugging screen.
3. Select **Inspect without enrolling** after choosing the desired options. Inspect checks identity, user, storage and applicable builds, but does not enroll the box. Resolve low storage or an identity mismatch first. A previously saved box belongs under **Fleet → Reconnect**, not the new-device form.
4. For the first reference, leave household build pinning off until a baseline exists. Use a compatible Gander QLauncher build and a TumbleTV build with scene support. Stable and preview releases are separate. Record the tested version codes.

### Make Home and Live TV match

1. Turn on **Home screen**. Switch the preview between **QLauncher** and **TumbleTV**. The preview uses sample content, not a copy of anyone's guide.
2. Start with **Ridge → Slate dark → Circles → Small → Shown → Left**. The managed Home clock is 24 sp. Other scenery choices are Valley, Shore, Boreal, Sienna and Orbit. Slate light and Color, tiles, larger sizes, hidden labels and a right-hand clock are also available.
3. Arrange the **Home row** in viewing order. A simple example is Live TV, Silo and YouTube. This is not a fixed template: remove Silo if unused, add a compatible catalog app such as Cannoli or Jellyfin, or customize labels. The row supports up to 16 tiles. Keep a smaller row if you want every app immediately visible.
4. Use **Install without a Home tile** for up to 12 extra catalog apps. Removing an item from a plan does not uninstall it. A custom tile needs its application installed and enabled. The launcher controls Home; matching TumbleTV uses a separate appearance command. Third-party apps retain their own interfaces.
5. Enable **Live TV**. Choose a room login or explicitly select **Use the household login on this box**. A shared login shares policy and telemetry, not device identity. Each TV still has its own verified serial. Avoid giving recipients this login.

### Add optional services

| Choice | What to do | What still needs verification |
|---|---|---|
| Silo | Select Silo, enter its HTTPS server address, deploy, then approve the displayed activation code in Silo's browser flow. | Confirm the intended account and leave the profile picker visible for **Check Silo sign-in**. The picker alone cannot identify the account. |
| WireGuard | Choose a unique peer for the travel box. Select **Home services only** or **Everything through home**. Review blocking behavior before enabling it. | Confirm a new handshake and access to home services on a different network. A tunnel interface alone is insufficient. |
| Extra apps | Select a trusted package for the row or install-only list. | Verify the app opens and complete its own pairing if necessary. |
| Factory cleanup | Start with reversible disabling. For removal, review each exact app and keep a functioning stock Home fallback. | Removal deletes selected app data. Factory originals remain on the system partition. Installer archives do not restore application data. |

### Deploy and prove the result

1. Review the target, app list, cleanup, restart and service choices. Save a named deployment profile for reuse. Choose **Deploy**. Follow Android prompts on the device; do not bypass platform protections.
2. In **Operations**, check each step rather than relying on the final screen. If pairing is interrupted after enrollment, reconnect the saved TV and rerun only the unfinished portion.
3. After a requested reboot, press Home. Leave the entire row visible, then choose **Verify saved Home**. Confirm the fallback, clock side and tile order. If Silo was selected, complete activation last. Use **Apply Silo only** for an unfinished sign-in.
4. Open Live TV. Check profile, guide order, local listings and one permitted channel. Press OK to preview, OK again for fullscreen, Back for the guide. Compare the scene and focus color with Home. Test the remote before copying this setup.
5. For travel, repeat the service check over a permitted external network. A working home-LAN test does not establish off-site operation. Do not expose the admin console to perform this test.

## Repeat the setup

1. Capture the **household baseline** from the working reference box. A deployment profile stores choices; a baseline retains verified builds and the saved Home layout. Neither is a full disk image or a copy of another person's accounts.
2. On a new TV, load the profile, select **Use household builds for this deployment**, inspect, then deploy. Missing pinned apps can be installed; a conflict, newer installation or active pilot can block setup. Review the mismatch rather than forcing a downgrade.
3. For existing rooms use **Compare household**. Select one, a subset or all intended rooms. Match the layout separately from app versions. For a style-only refresh choose **Keep accounts and tunnel unchanged** and explicitly turn off cleanup and restart if unnecessary.
4. For an app-only rollout, use **Deploy** for immediate work or **Fleet plans** for a scheduled job. Review target-specific overrides. In **Fleet history**, inspect waiting, failed and completed rooms separately. A room with an identity mismatch must be verified again, not blindly retried.
5. After a reset, reconnect the existing room by serial. Reload its profile, check account mapping and use a fresh VPN handshake. Never clone a WireGuard peer across devices.

### Test a release before promoting it

1. Keep the working APKs and a consistent backup of controller state. Confirm package name, signing identity, version code and checksum. An APK with the right filename is not proof of identity.
2. In Box setup, check the candidate and start a reference-first pilot. The reference updates in place when eligible. Check that Fleet history reaches review and other rooms are still waiting.
3. Verify Home, guide, remote navigation, account restrictions, normal playback, background/resume and recovery. Use the [isolated playback lab](https://github.com/neilyboy/tumbletv/blob/feat/gander-look/tools/README.md) for intentional interruptions instead of disrupting an actual provider.
4. Approve remaining household rooms only after the reference passes. Recheck failed rooms and compare the baseline after completion. Do not change the reference midway. App promotion is separate from publishing a stable GitHub release.
5. If the pilot fails, keep other rooms on the working version. Retain the reports and fix forward with a newer compatible build. Android may reject a downgrade; uninstalling can erase local preferences and logins.

## Maintain the lineup

1. Add or change one provider at a time. Check the next scheduled catalog result and guide result. In **Guide inbox**, review new and renamed groups. Use **What's new** where available, **Hidden**, **Directory** and **Set aside** to find content outside the everyday guide.
2. Route groups you trust and review language or schedule conflicts separately. Future additions in known groups can follow accepted routes. New groups, ambiguous stations and proposed merges still need review. Avoid assuming that every inventory entry belongs on every TV.
3. Before removing a provider, inspect channels with only one source, guide coverage and VOD dependencies. Disable first, compare the draft and test a limited edition. Re-enable if coverage regresses. Remove only after confirming the replacement.
4. Publish to one login, reload and inspect the actual guide. **All accounts** replaces the pilot scope. **Restore previous** switches editions, not provider credentials, deleted accounts or database contents. Keep an independent backup.

## Read the evidence

Open **Box setup → Household playback**. Select a room and enable local history if desired. The controller samples an open player about once a minute, checks idle rooms less often and rechecks suspected gaps. The separate ten-minute watch needs a visible tab. Neither path tunes a channel.

| Observation | Interpretation and next action |
|---|---|
| Video advancing, relay gap | The buffer may still be feeding the decoder. Recheck before restarting anything. |
| No frame advance, relay current | Check pause, menus, Wi-Fi, audio and decoder events. A single sample does not prove a freeze. |
| Several rooms stall together | Compare ChanMesh relay interruptions, slot use and host networking before changing TV settings. |
| Shared login, several streams | Timing cannot be assigned reliably to one TV. Use actual TV frame samples or separate logins. |
| Retry avoided | Playback recovered before a planned retry. This is not a new stream request. |
| Ready after retry | The decoder reached ready state. Confirm moving frames and audio separately. |
| Retry limit reached | Check availability and permissions. Do not keep forcing reconnects or cycling providers. |

History holds hourly totals for up to seven days and the latest 60 events per room. Overlapping error samples are not unique failures. Older players do not report the newer recovery events. A visible guide request is not evidence of video, and a moving picture does not establish audio quality.

## Recipient handoff

1. Use **Friends & Family**, not household enrollment. Start with a clean box without personal accounts. Pair locally and inspect its identity.
2. Choose **Essentials** for QLauncher and Tiviate, **Standard** for the additional Silo and Electric Eel apps, or the TumbleTV kit. Customize the selection; Silo is optional. Do not load a household account, a personal VPN peer or a private backup.
3. Apply, verify Home and the installed package list, then inspect again. Let the recipient enter their own credentials. Test the actual device with the recipient before calling the handoff complete.
4. Remove debugging authorization when it is no longer needed. Verify that the recipient is not listed as a managed household target. An inventory check is not a sign-in test.

## Keep private state private

Store Docker volumes, APK archives, ADB keys, VPN configurations, provider URLs, database keys and controller exports outside public repositories. Never post a real M3U, XMLTV URL, screenshot of account settings, activation code or raw device log. Use generated examples for bug reports. Back up before upgrades and rehearse restoration on isolated storage.

For detailed controls see [fleet plans and recovery](FLEET.md), [ChanMesh operations](https://github.com/neilyboy/chanmesh/blob/feat/operations-console/OPERATIONS.md), [Guide Studio](https://github.com/neilyboy/chanmesh/blob/feat/operations-console/STUDIO.md) and [TumbleTV controls](https://github.com/neilyboy/tumbletv/tree/feat/gander-look#remote-control-model).
