<div align="center">
  <img src="assets/icon.png" alt="Icetray" width="128" />

  # IceTray

  IceTray is an Icecast stream player for Windows, macOS, Linux, and Android, plus a web player in the browser.

</div>

<p align="center">
  <img src="img/screenshots/tour.webp" alt="A tour of IceTray: stations, now playing, history and adding a station" />
</p>

## Screenshots

Click any screenshot to see it full size. All data shown is made up. These are from the web player.

<table>
  <tr>
    <td width="50%" align="center">
      <a href="img/screenshots/stations.png"><img src="img/screenshots/stations.png" alt="Stations" /></a>
      <br /><sub>Stations</sub>
    </td>
    <td width="50%" align="center">
      <a href="img/screenshots/now-playing.png"><img src="img/screenshots/now-playing.png" alt="Now playing" /></a>
      <br /><sub>Now playing</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <a href="img/screenshots/history.png"><img src="img/screenshots/history.png" alt="Recently played" /></a>
      <br /><sub>Recently played</sub>
    </td>
    <td width="50%" align="center">
      <a href="img/screenshots/add-station.png"><img src="img/screenshots/add-station.png" alt="Adding a station" /></a>
      <br /><sub>Adding a station</sub>
    </td>
  </tr>
</table>

## Features

- **Your own stations**: add them one at a time, or import an `.m3u`, `.m3u8` or `.pls` playlist. A playlist link works as a station address too. IceTray does not fetch station directories.
- **Groups, search and reordering**: keep a longer library tidy, and drag stations into the order you want
- **Test before saving**: check that an address answers and uses a format IceTray can play
- **Now playing and history**: track titles as they change, and a list of recently heard tracks
- **Sleep timer**: stop playback after a set time
- **Reconnects by itself**: recovers from dropped or stalled streams. Pause disconnects, and resume rejoins the live broadcast.
- **Stream crossfade**: blend between stations when you switch (0–8 seconds)
- **Desktop system tray**: playback controls, the current track, and next and previous station
- **Android**: notification, lock-screen and Bluetooth controls, and station selection in Android Auto
- **Web player**: the same interface in the browser at `/player/` on the website, installable as an app. Stations stay in that browser.
- **Stream artwork**: upload images stored locally on each device
- **Import and export**: back up or move your library and artwork as a single `.zip`
- **Autoplay**: optional playback when the app launches
- **Headless mode**: terminal-only binary for servers

### Formats

The desktop and headless apps play **MP3** and **Ogg Vorbis**. AAC, Opus and FLAC streams are reported as unsupported there. Android and the web player use the platform's own decoder, so support depends on the device or browser. HLS playlists are not supported on desktop.

A web player served over HTTPS cannot play `http://` streams, because browsers block them.

### Keyboard shortcuts

| Key | Action |
|-----|--------|
| Space | Play or pause |
| ← → | Previous or next station |
| ↑ ↓ | Volume |
| 1–9 | Play that station |
| S | Stop |
| N | Add a station |
| H | History |
| / | Search |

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

For headless, download `icetray-headless-linux-amd64` or `icetray-headless-linux-arm64`. It can play an address, or a station from your saved library:

```bash
./icetray-headless-linux-amd64 --stream https://icecast.example.com/stream.mp3
./icetray-headless-linux-amd64 --list
./icetray-headless-linux-amd64 --station "My station" --volume 60
```

`--station` takes a name or a number from `--list`. Track titles and connection problems are printed as they happen.

### Android

Install the release APK on your device or get it on [Google Play](https://play.google.com/store/apps/details?id=uk.co.jdbnet.icetray). On first launch, allow notifications so playback controls appear while the app is in the background.

Stream library and artwork stay in the existing `filesDir/IceTray` directory, so updates keep your saved stations.

In **Android Auto**, IceTray lists your saved stations; choose one to play it. Add and edit stations on the phone. An APK installed outside Google Play only appears in Android Auto with *Unknown sources* enabled in Android Auto's developer settings.

### Windows

Use the `*-setup.exe` installer from releases.

Launch on login creates a shortcut in your Startup folder.

### macOS

Download `icetray-macos-universal.zip` from [Releases](https://github.com/jdbnet/icetray/releases/latest), unzip, and move **icetray.app** into **Applications**.

First launch: right-click **icetray** and choose **Open**, or allow the app in **System Settings → Privacy & Security** if Gatekeeper blocks it. If needed:

```bash
xattr -dr com.apple.quarantine /Applications/icetray.app
```

## Development

The interface in `frontend/` is Angular with spartan/ui and Tailwind CSS, and needs Node 24.

```bash
cd frontend
npm ci
npm run build       # desktop and Android
npm run build:web   # web player
```

Both write to `frontend/dist`, so run `npm run build` again before compiling the app after a web build.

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