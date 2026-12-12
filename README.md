<div align="center">
  <img src="assets/icon.png" alt="Icetray" width="128" />

  # IceTray

  IceTray is an Icecast stream player for Windows, macOS, Linux, and Android, plus a web player in the browser.

</div>

## Features

- **Web player**: The same library and controls in the browser at `/player/` on the website. Stations stay in that browser. Backup and restore uses the same `.zip` as the desktop and Android apps. Tray controls, crossfade, and Icecast metadata stay in those apps.
- **Modern player UI**: Stream library, artwork, volume, and now playing info
- **Desktop system tray**: Background playback with Play, Pause and Stop
- **Embedded audio engine**: Powered by `gopxl/beep` with internal buffering for network hiccups
- **Configurable stream crossfade**: Blend between stations when you switch (0–8 seconds, adjustable in Settings)
- **Android media session**: Kotlin `MediaSessionService` for notification, lock-screen, and Bluetooth controls
- **Icecast metadata**: Best-effort now playing via `/admin/publicstats.json` (Icecast 2.5+) with legacy `status-json.xsl` and ICY stream fallback
- **Stream artwork**: Upload images stored locally on each device
- **Import and export**: Back up or move your station library and artwork as a single `.zip` across desktop and Android
- **Autoplay**: Optional playback when the app launches
- **Headless mode**: Terminal-only binary for servers (`--stream` flag)

![IceTray Screenshot](docs/screenshot.png)

## Downloads

Get the latest build from [GitHub Releases](https://github.com/jdbnet/icetray/releases/latest).

| Platform | Artifact |
|----------|----------|
| Linux (headed/desktop) | `icetray-linux-amd64`, `icetray-linux-arm64` |
| Linux (headless) | `icetray-headless-linux-amd64`, `icetray-headless-linux-arm64` |
| Windows | `icetray-windows-amd64.exe`, `icetray-windows-arm64.exe` |
| Windows (installer) | `icetray-windows-amd64-setup.exe`, `icetray-windows-arm64-setup.exe` |
| macOS | `icetray-macos-universal.zip` (`icetray.app`, universal arm64 + amd64) |
| Android | `icetray-android.apk` or [Google Play](https://play.google.com/store/apps/details?id=uk.co.jdbnet.icetray) |
| Debian/Ubuntu | `icetray_*_amd64.deb`, `icetray_*_arm64.deb`, `icetray-headless_*_amd64.deb`, `icetray-headless_*_arm64.deb` |
| Arch Linux | `icetray-*-x86_64.pkg.tar.zst`, `icetray-*-aarch64.pkg.tar.zst` |

---

### Linux

Install from our APT repository...

```bash
curl -fsSL https://apt.jdbnet.co.uk/install/stable.sh | sudo bash
sudo apt install icetray
sudo apt install icetray-headless
```

Or from the pacman repository...

```bash
curl -fsSL https://pacman.jdbnet.co.uk/install/jdbnet.sh | sudo bash
sudo pacman -S icetray
sudo pacman -S icetray-headless
```

Or for other distros...

Download the binary from [Releases](https://github.com/jdbnet/icetray/releases/latest) and run it to install. Ensure you have ```libgtk-3-0```, ```libwebkit2gtk-4.1-0``` and ```libasound2``` installed.

For headless, download `icetray-headless-linux-amd64` or `icetray-headless-linux-arm64` and run with this command...

```bash
./icetray-headless-linux-amd64 --stream https://icecast.example.com/stream.mp3
```

### Android

Install the release APK on your device or get it on [Google Play](https://play.google.com/store/apps/details?id=uk.co.jdbnet.icetray). On first launch, allow notifications so playback controls appear while the app is in the background.

Stream library and artwork stay in the existing `filesDir/IceTray` directory, so updates keep your saved stations.

### Windows

Use the `*-setup.exe` installer from releases.

Launch on login creates a shortcut in your Startup folder.

### macOS

Download `icetray-macos-universal.zip` from [Releases](https://github.com/jdbnet/icetray/releases/latest), unzip, and move **icetray.app** into **Applications**.

First launch: right-click **icetray** and choose **Open**, or allow the app in **System Settings → Privacy & Security** if Gatekeeper blocks it. If needed:

```bash
xattr -dr com.apple.quarantine /Applications/icetray.app
```

## GoStream

To run your own Icecast radio stream, see [GoStream](https://github.com/jdbnet/gostream)

## Licence

IceTray, a multiplatform Icecast stream player
Copyright (C) 2026 JDB-NET Limited

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

See the [LICENSE](LICENSE) file for the full licence text.