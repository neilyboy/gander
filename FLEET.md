# Gander | Fleet rollout edition

Use Workspace or Ctrl/Cmd + K to search local tools. Bookmark #family, #fleet, #plans/history or #plans/sync on the Gander origin. Navigation contains no account or TV identifiers and does not send a remote command. Refreshing restores the section, not an unfinished form. Check TVs reads installed TumbleTV build codes and available storage; below 512 MiB is a review flag, not permission to erase anything. Playing counts only individually mapped rooms.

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
