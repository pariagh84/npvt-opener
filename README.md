<div align="center">

<img src="docs/images/icon.png" width="128" alt="NPVT Opener icon">

# NPVT Opener for Windows, Mac and Linux

**Open NPV Tunnel `.npvt` files on a computer, and connect to the fastest server inside with one press.**

[![Latest release](https://img.shields.io/github/v/release/pariagh84/npvt-opener?label=release&color=1f9d5c)](https://github.com/pariagh84/npvt-opener/releases/latest)
![Windows, macOS and Linux](https://img.shields.io/badge/Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-2b2b2b)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-2b2b2b)](LICENSE)

### [Download for Windows, Mac or Linux](https://github.com/pariagh84/npvt-opener/releases/latest)

[Website](https://pariagh84.github.io/npvt-opener/) · [راهنمای فارسی](README.fa.md)

<img src="docs/images/screenshot.png" width="720" alt="NPVT Opener for Mac: an empty window waiting for an .npvt file, and the same window connected to a server">

<sub>Shown with example servers.</sub>

</div>

Someone sent you an `.npvt` file, but NPV Tunnel is a phone app and you are on a computer. NPVT Opener opens the file, shows the servers in it, and connects your computer through them. It is free and open source, and it needs no account and no Terminal commands.

It is **unofficial** and not connected to NPV Tunnel's developers.

> [!NOTE]
> So far it has been tested with files made for testing, not with files exported by NPV Tunnel itself. If yours does not open, please [open an issue](https://github.com/pariagh84/npvt-opener/issues) with the error message. Do not attach the file, because it gives access to someone's servers.

## What it does

- **Opens files simply.** Double-click an `.npvt` file, drop it on the window, or paste a config.
- **Connects in one press.** The power button tests the servers and connects to the fastest.
- **Skips dead servers.** After connecting, it checks that pages really load. If the server it picked is dead, it tries the next one.
- **Knows the newest settings.** Configs that hide the server's name with Decoy222, a split greeting or IPv6 (`dialMode` and `finalmask`) work too.
- **Keeps the file's secrets.** You see server names, never their addresses or keys, as the file's creator intended.
- **Covers the whole computer.** Every app goes through the connection, including games and the terminal. If the connection drops, traffic waits instead of leaking out.
- **Cleans up after itself.** Your network settings are put back when you disconnect or quit, and after a crash.

## Install

| System | Download from the [latest release](https://github.com/pariagh84/npvt-opener/releases/latest) | Then |
|---|---|---|
| **Windows** 10 or later | the file that ends in `windows-amd64-setup.exe` | Open it. If SmartScreen appears, choose **More info > Run anyway** |
| **Mac** with Apple silicon, macOS 13 or later | the `.dmg` file | Drag **NPVT Opener** into **Applications** and open it. Then allow it in **System Settings > Privacy & Security > Open Anyway** |
| **Linux** (Ubuntu 22.04, Debian 12 or later) | the `.deb` file, `amd64` for most computers | `sudo apt install ./` and the file's name |

The warnings appear because the app is not registered with Microsoft or Apple, which costs money every year. You only see them once. There is also a portable `.zip` for Windows and a `.tar.gz` for other Linux systems. Each release lists SHA-256 checksums, so you can check that your download is intact.

## Use

Turn off any other VPN, open your file, and press the power button. It turns green when you are connected. Press it again to disconnect.

To use a specific server, click it and press **Connect** or **Switch**. **Test all** measures every server in the file. The **⋮** menu has a speed test and **Forget this file**.

## What it can open

| | Supported |
|---|---|
| `.npvt` files with VLESS, VMess, Trojan or Shadowsocks servers | Yes |
| Copied text that starts with `NPVT1` | Yes |
| SSH servers inside an `.npvt` file | No, they are skipped |
| `.npvs` files | No |
| Files that have expired, or are locked to a device or password | No, the app respects the lock |

NPV Tunnel does not document its expiry and lock settings, so recognising them is a best effort.

## Before you rely on it

- **You are trusting whoever made the file.** The owner of a server can see which sites you visit, though not what you do on sites that use HTTPS. Only open files from people you trust.
- **Your computer asks for permission.** Covering every app needs administrator rights. macOS asks for your password once each time you open the app, and Windows and Linux ask when you connect. On a Mac you can do without it: turn off **Cover every app on this Mac** in the **⋮** menu. Then only browsers and other apps that follow the Mac's proxy settings are covered.
- **What has been tested.** The Windows and Linux versions were tested on GitHub's machines, and the Mac version on a real Mac. If something does not work, please open an issue.

The app has no ads, accounts or analytics. It contacts the servers in your file, YouTube to test whether a server works, and Cloudflare or CacheFly when you run a speed test. It remembers the last file you opened by keeping a copy on your computer, still encrypted. **Forget this file** deletes that copy.

## Questions

<details>
<summary><b>What is an .npvt file?</b></summary>

It is a settings file exported by NPV Tunnel, a VPN app for phones. It holds one or more VPN servers in encrypted form, so people can share a connection without showing its details.
</details>

<details>
<summary><b>How do I open an .npvt file on a computer?</b></summary>

Install NPVT Opener and double-click the file. If another app opens instead, right-click the file and choose **Open with** and then **NPVT Opener**.
</details>

<details>
<summary><b>Can it show or export the server's address?</b></summary>

No. The details are hidden because the file's creator chose to hide them.
</details>

<details>
<summary><b>Windows or macOS warns about the app. Is something wrong?</b></summary>

No. Both show this for any app whose maker is not registered with them, which costs money every year. The table under [Install](#install) says what to press.
</details>

<details>
<summary><b>No server answers. What can I do?</b></summary>

Check that no other VPN is running. If it still fails, the servers may be down or blocked on your network, so ask the sender for a newer file.
</details>

<details>
<summary><b>How do I remove it?</b></summary>

Choose **Forget this file** in the **⋮** menu first if you want the saved file gone. Then disconnect, quit, and uninstall the app in Windows Settings, move it to the Trash on a Mac, or run `sudo apt remove npvt-opener` on Linux.
</details>

Don't have a file? [MahsaNG](https://github.com/pariagh84/mahsang-desktop-mac) finds free servers for you.

## Build from source

Every push builds the Windows and Linux versions on GitHub, in [`build.yml`](.github/workflows/build.yml). For the Mac version you need [Go](https://go.dev/dl/) and the Xcode command line tools.

```bash
git clone https://github.com/pariagh84/npvt-opener.git
cd npvt-opener
mkdir -p /tmp/build
bash packaging/package.sh "$PWD" /tmp/build "$PWD/NPVT-Opener.dmg"
```

Run the tests with `go test ./...`.

| Folder | What it does |
|---|---|
| `internal/npvt` | Reads `.npvt` files and checks their expiry and locks |
| `internal/core` | Runs [Xray-core](https://github.com/patterniha/Xray-core), which carries the traffic |
| `internal/fulltunnel` | Sends the traffic of every app through the connection |
| `internal/sysproxy` | Changes the system's proxy settings and puts them back |
| `internal/ui` | The window, built with [Fyne](https://fyne.io) |

## Credits and license

- [WireGuard for Windows](https://git.zx2c4.com/wireguard-windows): the code that stops names from being looked up outside the tunnel. MIT license. The Windows version also contains [Wintun](https://www.wintun.net), unmodified.
- [patterniha/Xray-core](https://github.com/patterniha/Xray-core): the version of Xray-core that carries the traffic, with Decoy222. MPL-2.0, unmodified.
- [FrontierTM/Pantegnos](https://github.com/FrontierTM/Pantegnos): the `.npvt` reader. AGPL-3.0.
- [bhdrnmatin/MahsaNG_Desktop](https://github.com/bhdrnmatin/MahsaNG_Desktop): the connection engine is adapted from it. MIT license.

This project is licensed under [AGPL-3.0](LICENSE). The MIT notice for MahsaNG_Desktop is in [LICENSE-MahsaNG_Desktop.txt](LICENSE-MahsaNG_Desktop.txt). NPV Tunnel is the property of its developers, and none of its artwork is included here.
