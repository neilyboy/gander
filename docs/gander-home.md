# Gander Home pilot

Start with the suggested Live TV and YouTube tiles or build a layout with 1 to 16 tiles. In Apps, add a trusted APK source and Android package name, enable Offer in Home and save. This also makes it available for manual selection in Friends & Family, without automatically installing it. Select a tile in Home to rename it, change artwork or move it. Removing a tile is not an uninstall. Additional launchers are not supported as custom tiles. APK package matching is not publisher verification.

Select any tile and search Material Design Icons by name, for example mdi:television-play, mdi:movie-open-play or mdi:youtube. Choose an individual color or follow the theme accent. Custom PNG, WebP and JPEG files are flattened in the browser. Do not use personal or confidential images for shared setups. Save PNG exports the selected tile; Save revision keeps editing choices in browser storage. Artwork is included in new layouts, not in appearance-only themes. Existing devices can receive verified PNGs in Downloads for manual assignment. Repeated changes with different artwork leave separate files.

Check the household device, close the player and choose Apply TumbleTV colors. A compatible build confirms the appearance-only command. Restore local colors removes that overlay. Changes appear the next time the TV opens TumbleTV. The controller does not launch the app or send credentials. Choose individual colors locally in TumbleTV to override the remote palette.

Material Design Icons: https://pictogrammers.com/library/mdi/ and https://github.com/Templarian/MaterialDesign-JS/blob/master/LICENSE

Build the web client before compiling the server, or use the included Dockerfile. Open Gander Home in the signed-in LAN console. No new background workers or external media queries are required.

## Household

Games (Cannoli) and Jellyfin are optional tiles. Each has its own icon editor and position. Cannoli is not a default install. Gander requires Android 9+, a supported ARM ABI and 1.5 GiB free before installing, and checks the official APK package and release digest. Pair a controller in TV settings and select your own games folder. See https://cannoli.dev/documentation/getting-started/ and https://cannoli.dev/documentation/playing-games/ for first-run requirements.

## Travel planning

The TV check only reads package and VPN settings; it cannot prove a tunnel is working. A travel box stays a household device. Never include a WireGuard configuration, private key, server address or household login in a recipient profile or launcher export.

Use a unique revocable peer per travel TV with an isolated VPN address for the home media gateway. Restrict access to the required ChanMesh playback and guide service, not the management console, ADB or the rest of the LAN. Prefer a distinct tunnel address to avoid overlapping vacation Wi-Fi subnets. Use a dedicated streaming-only login and keep the same ChanMesh proxy and account limits. Do not use a provider URL as a fallback.

With a route only to the gateway, home-proxied streams originate at home but other TV apps use the travel internet. A home exit for all traffic requires a full tunnel with suitable routing, DNS and IPv6 handling. Android always-on and lockdown support must be tested on the particular firmware. Only enable a kill switch after verifying recovery from a captive portal. Reference: https://developer.android.com/develop/connectivity/vpn

Before handoff, test from a separate hotspot, cold boot and rejoin Wi-Fi. Verify authenticated gateway identity before sending media credentials. Disconnect the tunnel during playback and confirm no direct fallback. Reconnect, confirm single-stream joining, test sleep/wake, then revoke the test peer and verify access ends. Until those tests pass, do not advertise unattended travel mode.

## Appearance deployment

Choose a player and check a single idle pilot first. Check all TVs runs serially and only inspects saved devices. Installed versions are not release comparisons. The review button preselects missing packages in Deploy; it does not remove extras, enable disabled packages, change Home or sign anyone in. Check playback and the target list before confirming.

Save revision retains up to twenty designs in this browser. Create QLauncher theme saves a new appearance-only .qltheme in Configs. Back up the existing launcher first. Use Deploy / Send config on one idle pilot. Finish the import on TV; a successful transfer is not proof of application. Check wallpaper, Home after reboot, remote navigation and every selected app. Restore the previous launcher backup if needed.

## New recipient

Use Prepare a new box for a new, independently paired device. Select QLauncher, the complete tile selection and Home to enable the optional layout. The server refuses a full layout if QLauncher is already listed, including retained packages. The generated .qlbackup uses the installed launch activities, original PNG artwork and custom titles. It is not a copy of a household export. Confirm the import on TV. If storage permission is needed use the TV's file picker in Downloads. For an existing launcher, deselect the layout before retrying.

The generated archives are plain ZIP presentation files only. Never add passwords or account settings. Do not redistribute captured launcher backups. Use the recipient's own player setup and Silo pairing on TV, verify after reboot and revoke debugging before handoff. Automatic sign-in, remote recipient access and unattended theme confirmation are not included.

Format reference: https://github.com/cygnusx-1-org/qlauncher/tree/c88fe06/app/src/main/java/org/cygnusx1/qlauncher/settings/backup
