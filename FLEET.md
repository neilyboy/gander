# Gander | Fleet rollout edition

In Fleet history, overlapping five-minute log samples are not separate outages. The pilot groups observed error timestamps within five seconds and reports coverage since grouping was enabled. A clean sample requires verified video motion, readable zero error counts, no new reconnect or retry limit, and no observed relay gap. Idle, missing verification and samples more than 90 seconds apart break the streak. Ready after retry is an app signal, not proof of a rendered picture.

Use Workspace or Ctrl/Cmd + K to search local tools. Bookmark #family, #fleet, #plans/history or #plans/sync on the Gander origin. Navigation contains no account or TV identifiers and does not send a remote command. Refreshing restores the section, not an unfinished form. Check TVs reads installed TumbleTV build codes and available storage; below 512 MiB is a review flag, not permission to erase anything. Playing counts only individually mapped rooms.

## Match household TVs

**Reference playback** appears in Fleet history while a TumbleTV candidate is awaiting review. Enable local playback history for the reference room in Box setup. Gander checks the installed APK checksum during foreground samples and keeps the pilot counters separate from earlier versions and other rooms. It does not open a channel. No verified video means no qualifying motion sample, not a failed installation. The view shows up to seven days for this job; clearing local room history also clears its pilot evidence. Error windows can overlap. A login gap is not necessarily a room interruption. Confirm navigation, audio and recovery separately before you approve the other boxes.

**Approval check:** Review the remaining TV names and playback warnings in the confirmation. If a new retry, still sample, parser alert or other warning appears while you are reviewing, Gander rejects the older confirmation. Refresh Fleet history and inspect the new evidence before deciding again. Normal additional moving samples do not force a restart of the review. This is a manual decision, not automatic certification. API clients approving a TumbleTV reference pilot must echo the matching Evidence.ReviewID from GET /api/plans in the approval request.

**Local playback history** is optional for each saved household TV and runs on the Gander controller, not in a browser. It keeps up to seven days of hourly sample counts and the latest 60 events in private local storage. Active samples are about a minute apart; idle or unavailable boxes are checked about every three minutes. Busy deployments take priority. Missing readings do not count as video stalls. A possible frame stall or login packet gap schedules one read-only recheck after about 15 seconds. No automatic tuning, restarting or waking. Pause stops future sampling. Clear erases saved results without changing the setting. Shared login events are not room-specific. These counts are not uptime or unique error totals.

**ChanMesh login activity** compares the TV sample to the current relay session. A packet age of three seconds or more is a gap, not proof of a frozen screen. A player error within 15 seconds of the latest relay incident is a timing match, not a confirmed cause. Relay recovery means new packets arrived; look for advancing frames separately. With multiple streams, no active stream, or an older relay, Gander withholds timing attribution. Shared login evidence is not a room identifier.

For reconnects, choose a saved TV in Box setup and use **Check playback** or **Watch for 10 min**. The latter samples about every 15 seconds while the tab is visible. The last 40 samples live only in this view. Each check compares two Android frame timestamps and reads Wi-Fi signal, an IPv4 tunnel interface and the existing login's stream count. No media requests, remote keys or launches. A tunnel is not proof of reachability, and shared-login counts are not per-TV counts. The TV counts ExoPlayer playback errors and LoadTask array-index failures in up to five minutes of the current process's last 2,500 log lines. These counts overlap and are not reconnect totals. A channel change, menu or pause can interrupt frame sampling. Missing telemetry is not a pass.

In Box setup, select a saved TV and run **Compare household**. Storage review includes disabled apps and distinguishes writable installations or updates from factory originals. Free space is measured, not an estimate of recoverable bytes. Expand each room to select apps, then review the combined list. This operation uses saved layouts and installs, not draft changes. It erases selected app data, does not reboot, and never schedules a retry. Keep each selected TV idle on QLauncher. The controller checks the household identity and package snapshot again, backs up writable installers locally and reports each room separately. If interrupted, compare again; previously completed removals are not undone.

After resetting a saved TV, **do not forget it**. Finish Android setup on your LAN, enable debugging, then open Fleet and select **Reconnect** for that TV. Pair with the temporary popup address and code if needed. Enter the separate connect address and choose **Verify and reconnect**. A different serial is refused. A verified address change retains the room and baseline reference. In Box setup load the saved profile, check builds and review the account selections before deployment. A restored VPN peer needs a new handshake, not a timestamp from its previous installation.

If a pinned Home deployment stops during restart, select the saved TV in Box setup, leave the Home row visible, and choose **Verify saved Home**. This checks the last saved layout, not an unsaved draft. When available, the Android boot counter must advance. A requested startup VPN check confirms an interface, not remote connectivity. No apps are installed or launched by this check. If Silo approval was pending, use **Check Silo sign-in** with the profile picker visible. This confirms the picker, not which account is active. Neither check replays deployment.

For a new household TV select **A box that is not in the fleet yet**. Complete Android setup, authorize debugging on the TV and use the pairing code only if requested. The pairing port is different from the connect port. Enter the connect address, load a deployment profile and choose **Inspect without enrolling**. This checks the main user, Android inventory, at least 350 MiB of free space, stock Home if selected, and any requested household pins. It does not sign in or install apps. Deploy checks the identity again before enrollment. After enrollment retry from the saved TV rather than the new-box form. For an API client, send `fresh:true` to the build check and return the resulting `inspected` value with the deployment. Do not put device-specific results into portable profiles.

With the server stopped, `gander -monitor-once -data <directory>` processes one due check or retry using the existing schedule, then exits without opening the web console. It writes local history, not TV settings. Do not run a second process on a live data directory.

Use the Home and Live TV previews to compare the same scene with sample content. Choose up to twelve catalog apps under **Install without a Home tile**. Adding one to the row removes it from the install-only selection. Removing an app from the plan does not uninstall it. Matching split Silo installations are preserved, not replaced or paired by the household installer.

For a layout refresh, choose **Keep accounts and tunnel unchanged** after loading a profile. This is a per-run choice. It skips sign-ins and VPN configuration, not cleanup or restart. Check the deployment list before starting. After a pinned Home deployment, Gander verifies routing, fallback and the visible row. A fresh Android device still needs initial system setup, debugging authorization and any required on-device account approvals.

If monitoring is enabled, an unreachable household TV gets one read-only recheck after 15 minutes. A successful recheck updates the original report without changing the 12-hour schedule. No repair or reboot is scheduled. In Friends & Family, inspect a previously prepared recipient again to compare enabled apps, Home routing, fallback and remaining recommended cleanup. This does not enroll the TV or verify account playback.

In Box setup, select **Use household builds for this deployment** after choosing a TV and profile. Check saved builds compares local signed APKs with a registered household TV without launching apps. Home uses the pinned launcher. Live TV or a TumbleTV tile uses the pinned player. Deploy repeats the checks, installs missing packages only, and stops on a conflicting installation or active pilot. No automatic downgrade or catalog substitution. Changing targets resets the selection. Profiles remember the policy, not a specific version or baseline key. Reload the profile after a promotion. Optional apps, scene, login and VPN are still separate choices.

During a launcher pilot an idle TV with an existing active QLauncher accessibility override can recover a disabled stock system launcher. Gander never grants an override during this repair. If the fallback, routing or visible layout needs attention, correct the TV and use Retry now in Fleet history. Completed rooms stay complete. Signature, identity and integrity failures are not cleared by this action.

**Check visible Home screen** is separate from saved layout verification. Leave the selected TV on QLauncher with its full app row visible. Gander checks the pinned build and serial, reads Android UI geometry, then reports clock side and visible app order. No wake or key events, screenshots, or stored UI dumps. If an app is open, Home is offscreen, or card tags are unavailable, this is not a pass. It does not prove wallpaper, artwork, font size or colors.

Before rebuilding QLauncher run `sh tools/launcher/check.sh 0.2.0` with the intended upstream release tag. This uses a disposable checkout and tests the same clock patch, setting keys and accessibility tags used by the build script. It runs no upstream build and requires no signing key. Set `GANDER_INSTALLED_CODE` to the installed version code to reject non-upgrades. For an intentional rebuild on the same upstream tag set `GANDER_VERSION_CODE` to a higher Android code and increment `GANDER_BUILD`. The source check does not replace compilation, signer comparison or a Home screen test. Never replace the custom launcher with upstream APKs just because a newer tag exists.

Expand a tracked app to verify the saved APK with Android apksigner and compare each household installation by SHA-256. The Docker build includes the verifier and Java runtime. A matching file inherits the saved APK's verified signature. Split packages and different files are not assumed to have the same signer. They require manual review. Inspection does not modify TVs. Checking a different release downloads the APK to the controller and retains eligible builds.

Silo, Electric Eel and the Gander launcher can use a reference-first pilot only when every room has the exact pinned app, the other checks pass, and the release is a newer version with the same package and single verified signing certificate. Return TVs to managed Home for installation. Approve remaining TVs in Fleet history after testing the reference. A successful rollout changes only that app's pin. No application uninstall, account import, or automatic downgrade.

Launcher pilots use only the Gander fork's universal APK. A prerelease can be reviewed without replacing the stable catalog release. Before installation each room needs a working stock Home fallback, a visible saved app row, the expected clock side and idle playback. The update is in place. After installation Gander checks the Home route, clock side, reported 24 sp size and full app row. The same evidence is required on the reference TV at approval. No wallpaper or private app data is read. During a pilot the old baseline remains authoritative, so a difference on the test TV is expected. After all targets pass both launcher pins move together. Cancelling leaves installed apps in place.

For reference-first player updates only, a busy shared login can belong to another room. A sleeping or dreaming target may proceed only if its process list includes Android system_server and no TumbleTV process, its identity still matches, and local foreground, media and audio checks pass. Unknown account status still defers. Individual logins retain the normal playback hold.

**Track launcher and other home apps** is an optional browser setting. It compares the baseline with GitHub metadata for built-in public repositories when Box setup opens and hourly while it stays open. A different file is not proof of a newer version or compatible Android signature. Direct URLs, custom sources and disabled entries remain manual. No APK is downloaded or installed by this check.

**TumbleTV release pilot** checks the public upstream release-candidate channel when enabled in this browser, on opening Box setup and hourly while open. Start pilot downloads the reviewed asset, checks GitHub's SHA-256, Android package and newer version, and queues the reference TV first. Installation is in place, with playback checks and a verified backup of the prior APK. Android can refuse downgrades; this is not an automatic rollback or an account backup.

Test the reference TV yourself before choosing **Fleet plans → History → Approve remaining boxes**. Approval repeats the reference inspection. The original baseline stays pinned until every target passes. During the pilot an ordinary baseline comparison may flag the newer player. Cancel stops pending work without undoing completed installs. Only a successful full rollout advances the player pin and starts a new baseline history.

Under **Box setup → Household baseline → Automatic checks**, enable read-only checks to run now and every 12 hours from completion. This is off by default. The controller runs without a browser, skips recipient records, checks identity before and after inventory, and defers to busy setup or rollout tasks. Unreachable or unverified rooms are not repair candidates. No automatic repairs, account checks, wake commands or stream tests. Layout comparisons use saved settings, not the live screen.

Expand the latest timestamp for changes by room. The private data directory holds up to 28 scheduled results in household-checks.json. Pausing keeps history. Replacing the baseline starts a separate comparison window and replaces the old history on the next save. Manual checks do not change the schedule.

Use **Box setup → Household baseline** for a repeatable home layout. This is different from enrolling a new TV or preparing one for someone else.

1. On a paired reference TV, save the scene and app row in Box setup. Return the TV to Home. Capture or refresh the baseline. A refresh only affects future jobs. Keep personal details out of custom tile names.
2. Pick the first online TV, then the remaining household TVs. The reference is excluded. Each target must already have a verified identity, a mapped player account and TumbleTV. Set up new TVs individually first.
3. Choose a scope. The default matches the player and its scene only. **Also replace home row** requires an identical launcher, working tiles and a launcher export. **Match apps and home** instead installs supported pinned packages and replaces the layout, including on a TV without the launcher. It can wake a TV and overwrite local launcher customizations. It does not factory-reset the TV or copy application data.
4. Optional factory cleanup disables eligible factory packages only after Home is verified. The normal rollout waits for idle. **Interrupt playback now** explicitly permits stopping TumbleTV and interrupting use on the first attempt within 30 minutes of queueing. It is not a permanent setting. Retries and later starts use playback protection.
5. Review the exact rooms and submit. In **Fleet plans → History**, check the first TV before approving the rest. Offline targets retry. Cancel remaining work to stop future attempts. Completed changes stay in place. Review a failure before queueing a new job.

### What the baseline includes

The local snapshot contains the installed TumbleTV build, saved Slate choices, tile order and labels. When compatible, Gander retains the installed QLauncher and selected standalone Silo and Electric Eel application packages. The row can include other apps already installed and enabled on the target. Missing tiles, a newer target version, a changed catalog or an incompatible signing key need review. A matching-version split Silo installation is kept and reported separately; its version matches but it is not the same binary.

The baseline never transfers account sessions, sign-in details, VPN peers or private app data. Provision those per TV. When changing launcher signing keys, check that stock Home is available first. Gander will not automatically uninstall a conflicting launcher. Package archives are not backups of accounts or custom layouts. Keep controller data, device exports and APK archives private and out of source control.

### Verify the result

If a previous Vanilla launcher intercepts Home after reboot, select **Disable conflicting Vanilla launcher** during matching. This only targets the separate tv.vanilla.launcher package when its Home button service and QLauncher are both configured and a stock Home handler remains available. An app selected for the row or kept in the device's desired apps is excluded. The operation disables rather than uninstalls. Use Android app settings to re-enable it.

Check the Home button, app order, labels and clock position, then open the guide and test remote focus. A verified player scene means the player acknowledged saving the appearance. It does not prove service authorization, video playback or a working VPN. Confirm optional account activation on each new installation. For a future launcher upgrade, test capture, import, Home and reboot on the reference before refreshing the baseline.

## Friends & Family

Clean start is on by default at inspection. Let Android finish setup and queued app restores first. Recommended cleanup selects known promotional and streaming packages only. Cast and other optional features require a separate check. Unrecognized third-party or launchable apps stay visible for manual review. Keep all clears cleanup selections without changing the app preset.

Apply verifies identity, idle state and available space. Gander backs up package state, installs and checks selected apps and Home before cleanup, then rechecks the TV and main user. System bundles are removed for user 0 with data retained; non-system bundles and removable packages rejected by Android are disabled for user 0 where allowed. This is not a factory reset or firmware change. A package-list backup is not a user-data backup. Inspect again after reboot to catch restored apps. Review Operations for remaining packages and warnings before handoff.

Standard includes QLauncher, Tiviate, Silo and Electric Eel. Essentials uses QLauncher and Tiviate. TumbleTV kit swaps the Standard player. Custom presets store only a name, selected app IDs and a Home preference. Managed fleet defaults still use TumbleTV. Tiviate installs require a stable release from https://github.com/Amitk2108/tiviate/releases with a matching GitHub SHA-256 digest and app.tiviate package. No provider accounts or backups are imported.

The local recipients.json file is separate from the fleet and rollout ledger. Preserve it when migrating. It stores a serial-derived identifier, label, app choices, Home preference and last setup result. Do not put personal information or credentials in labels. Archived entries are historical only. To service a returning device, inspect it again on the LAN, review the app choices, and explicitly apply. There are no scheduled recipient updates or background connections. Setup checks idle state and requires at least 350 MiB available. Apps verified means package presence, not successful playback or account validation.

Use Friends & Family instead of Connect + remember for a new or factory-reset box that will leave the house. Complete Android setup without adding personal accounts, pair locally and inspect using the connection port. Inspect does not enroll the box. Review selected factory apps and choose QLauncher, a player and any optional services. Apply verifies the address and serial again. A local package backup remains on the controller; this is not a device wipe. No player configuration is imported. The recipient signs in on the box.

Test Home and the apps after reboot. Forget the paired computer, revoke debugging authorizations, switch off debugging and forget the staging Wi-Fi. Disconnecting ADB alone does not revoke trust. This workflow does not expose the controller or ChanMesh outside the LAN.

Overview refreshes ChanMesh account and request evidence every 30 seconds while visible. Check TVs is a separate manual device check. Unknown playback delays guarded installations. Shared activity is account-wide. A playlist or guide request is not proof of successful rendering. Select rooms, open Plan rollout, choose the first TV for a staged install, and confirm the target order in review. Keep the idle guard and approval pause enabled. Check the first screen and playback before approving remaining devices. Immediate deploy is separate from scheduled safeguards.

![Deploy selection with synthetic example rooms](docs/assets/gander-deploy.jpg)

## Install on a trusted LAN

The ZIP is a source release. Build it with Docker Compose; it is not a prebuilt image. Keep the admin port private. Never run an independent second controller against the same TVs during migration.

1. On the host, identify the current Compose project, image, data mount, port and environment overrides. Back up the entire private data volume, including the encryption key and ADB pairing state. Keep the old image. Never copy the backup into the build directory or repository.
2. Extract the release into a clean folder. Compare the supplied Compose file with your existing one. Preserve the exact project name, data mount at /data and any local overrides. The included file defaults to host networking and port 8780.
3. For a new installation run `docker compose up -d --build`. For an upgrade build with the existing project name and reviewed Compose configuration first, then recreate only the gander service during a quiet window. Do not remove volumes. If asked to set a new password on an upgrade, stop and check the volume.
4. Sign in privately. Check the box list and mappings. For rollback, stop the new instance, restore the original image and configuration, and restore the private backup if necessary. Server rollback does not undo app installs on TVs.

## One room first

In Fleet, inspect a saved box if it has no serial. Assign rooms to a group using the group field. Select a TV and open Deploy. Selection starts with that TV. Group buttons replace the selection, and individual checkboxes refine it. Search filters the view, not the targets. Review always lists the full selection.

1. **Check apps:** Choose TumbleTV or your catalog defaults. Review and run on one TV. In Operations, check the reported versions. Unknown means that a package name has not been established. This checks packages, not playlist freshness.
2. **Upload APK:** Use a trusted standalone build, not a split bundle. Drop it onto the upload area. Check the package, version code and SHA-256 against your release. Upload is not installation. Review and confirm on one idle TV. Android checks compatibility; a checksum alone does not establish trust. Test playback before sending the same build to the rest. Upload again for a separate run.
3. **Install apps:** Choose catalog entries, defaults or your saved fleet baseline. Catalog installs can include dependencies and permissions. They do not automatically send player logins from this screen.
4. **Send config:** Select a saved, shareable artifact. Back up current settings first. Do not clone personal logins. Some adapters stage a file or open the import screen; check Operations for manual steps. A completed file transfer does not prove an import.
5. **Sync Tumble TV:** Check the per-box and shared fallback mappings in Integrations. Requires sync enabled, a saved valid managed login and a matching managed Tumble TV build. Opens the player and may interrupt playback. This action does not create or reset accounts. It does not publish ChanMesh Studio drafts or prove a particular guide revision loaded.

## Fleet plans: scheduled deployments

1. In **Fleet plans → Profiles**, save a named app baseline. On a replacement TV, pair it, inspect the serial and run **Check installed apps** first. Compare the package inventory against the saved profile in History. An unknown package is not proof of a missing app.
2. Under **Schedule**, choose an app baseline or a saved APK. Select TVs and expand a room to override its apps for this job. A saved profile is an app selection, not a copy of system settings, subscriptions or passwords. Use Deploy → Send config for a separately reviewed app backup.
3. For repeatable APK rollouts, upload a trusted build in Deploy, verify the digest and press **Save to APK library**. The retained copy stays in the private volume until deleted. Catalog installations resolve releases at run time instead of pinning their bytes.
4. Choose the start in your browser's local time. Idle protection checks ChanMesh immediately before each scheduled installation. Unmapped, unavailable or busy accounts wait. It cannot detect playback in unrelated apps and is not a continuous lock. Immediate Deploy actions do not wait for idle.
5. Leave first-box approval enabled. Verify that TV before approving the rest in History. Offline checks retry every 15 minutes within the window. Expiry stops new starts, not an in-progress install. A hard failure stops later boxes. After an unexpected restart, inspect an interrupted job manually rather than blindly repeating it. Up to 200 scheduled job records persist locally.
6. **TV sync** reads authenticated request activity from the ChanMesh editions release. The last playlist or guide request is per login, not proof the TV rendered it. These checks never initiate provider stream probes.

For an isolated preview set GANDER_PREVIEW=1 with a separate private data folder. Preview jobs use a separate ledger and no worker runs. Do not promote the preview data folder to production. Keep Gander off the public internet.

## Immediate Deploy jobs

Use All boxes or a group, deselect exceptions and confirm the list. A single job handles boxes sequentially. Stop on first failure is on by default. Turning it off lets remaining boxes continue. Check Operations for failed and skipped targets. Immediate jobs do not retry automatically. Operations logs are held in memory and disappear at restart. Use Fleet plans for durable scheduling.

APK uploads are temporary (256 MiB each, four pending reviews, 15 minutes). A consumed upload is removed after the run. Review only builds you trust. Avoid overlapping older individual Provision and Apps actions with deployments. Keep logs, screenshots, keys, backups and all account data private.
### Checking a signed launcher update

Set `GANDER_PREVIOUS_APK` to the absolute path of a trusted previous universal APK when running `tools/launcher/build.sh` to check the output automatically. To check an existing build offline, use:

```sh
sh tools/launcher/verify.sh /trusted/previous.apk ./QLauncher-0.2.0-gander.2-universal.apk
```

Requires Android SDK build tools (`ANDROID_HOME` or a specific `BUILD_TOOLS` directory), Java, unzip and sha256sum. Both APK signatures must verify, with one matching signer, the expected package and a strictly higher version code. The candidate must contain both ARM architectures and have the matching Gander filename. Compare the printed SHA-256 with the published asset before starting a reference TV pilot. This check does not install or publish anything.
