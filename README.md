<div align="center">

<img src="docs/images/icon.png" width="128" alt="NPVT Opener icon">

# NPVT Opener for Mac

**Open NPV Tunnel `.npvt` files on a Mac, and connect to the fastest server inside with one press.**

[![Latest release](https://img.shields.io/github/v/release/pariagh84/npvt-opener?label=release&color=1f9d5c)](https://github.com/pariagh84/npvt-opener/releases/latest)
![macOS 13 or later, Apple silicon](https://img.shields.io/badge/macOS-13%2B%20Apple%20silicon-2b2b2b)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-2b2b2b)](LICENSE)

### [Download for Mac](https://github.com/pariagh84/npvt-opener/releases/latest)

[Website](https://pariagh84.github.io/npvt-opener/) · [راهنمای فارسی](README.fa.md)

<img src="docs/images/screenshot.png" width="720" alt="NPVT Opener for Mac: an empty window waiting for an .npvt file, and the same window connected to a server">

<sub>Shown with example servers.</sub>

</div>

Someone sent you an `.npvt` file, but NPV Tunnel is a phone app and you are on a Mac. NPVT Opener opens the file, shows the servers in it, and connects your Mac through them. It is free and open source, and it needs no account and no Terminal commands.

It is **unofficial** and not connected to NPV Tunnel's developers.

> [!NOTE]
> So far it has been tested with files made for testing, not with files exported by NPV Tunnel itself. If yours does not open, please [open an issue](https://github.com/pariagh84/npvt-opener/issues) with the error message. Do not attach the file, because it gives access to someone's servers.

## What it does

- **Opens files the Mac way.** Double-click an `.npvt` file, drop it on the window, or paste a config with Cmd+V.
- **Connects in one press.** The power button tests the servers and connects to the fastest.
- **Skips dead servers.** After connecting, it checks that pages really load. If the server it picked is dead, it tries the next one.
- **Keeps the file's secrets.** You see server names, never their addresses or keys, as the file's creator intended.
- **Covers the whole Mac.** Every app goes through the connection, including games and Terminal. If the connection drops, traffic waits instead of leaking out.
- **Cleans up after itself.** Your network settings are put back when you disconnect or quit, and after a crash.

## Install

1. Download the `.dmg` file from the [latest release](https://github.com/pariagh84/npvt-opener/releases/latest).
2. Open it and drag **NPVT Opener** into **Applications**.
3. Open the app. macOS will block it the first time, because it is not notarized by Apple.
4. Go to **System Settings > Privacy & Security**, scroll down, and click **Open Anyway**. You only do this once.

Each release lists a SHA-256 checksum, so you can check that your download is intact.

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
- **macOS asks for your password.** Covering every app needs administrator rights, so macOS asks once each time you open the app. To do without it, turn off **Cover every app on this Mac** in the **⋮** menu. Then only browsers and other apps that follow the Mac's proxy settings are covered.

The app has no ads, accounts or analytics. It contacts the servers in your file, YouTube to test whether a server works, and Cloudflare or CacheFly when you run a speed test. It remembers the last file you opened by keeping a copy on your Mac, still encrypted. **Forget this file** deletes that copy.

## Questions

<details>
<summary><b>What is an .npvt file?</b></summary>

It is a settings file exported by NPV Tunnel, a VPN app for phones. It holds one or more VPN servers in encrypted form, so people can share a connection without showing its details.
</details>

<details>
<summary><b>How do I open an .npvt file on a Mac?</b></summary>

Install NPVT Opener and double-click the file. If another app opens instead, right-click the file and choose **Open With > NPVT Opener**.
</details>

<details>
<summary><b>Can it show or export the server's address?</b></summary>

No. The details are hidden because the file's creator chose to hide them.
</details>

<details>
<summary><b>macOS says the app can't be opened. Is something wrong?</b></summary>

No. macOS shows this for any app that is not notarized by Apple, which needs a paid developer account. Follow steps 3 and 4 under [Install](#install).
</details>

<details>
<summary><b>No server answers. What can I do?</b></summary>

Check that no other VPN is running. If it still fails, the servers may be down or blocked on your network, so ask the sender for a newer file.
</details>

<details>
<summary><b>How do I remove it?</b></summary>

Disconnect, quit, and move the app to the Trash. To delete the saved file too, remove `~/Library/Application Support/NPVT Opener`.
</details>

Don't have a file? [MahsaNG for Mac](https://github.com/pariagh84/mahsang-desktop-mac) finds free servers for you.

## Build from source

You need [Go](https://go.dev/dl/) and the Xcode command line tools.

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
| `internal/core` | Runs [Xray-core](https://github.com/XTLS/Xray-core), which carries the traffic |
| `internal/fulltunnel` | Sends the traffic of every app through the connection |
| `internal/sysproxy` | Changes the macOS proxy settings and puts them back |
| `internal/ui` | The window, built with [Fyne](https://fyne.io) |

## Credits and license

- [FrontierTM/Pantegnos](https://github.com/FrontierTM/Pantegnos): the `.npvt` reader. AGPL-3.0.
- [bhdrnmatin/MahsaNG_Desktop](https://github.com/bhdrnmatin/MahsaNG_Desktop): the connection engine is adapted from it. MIT license.

This project is licensed under [AGPL-3.0](LICENSE). The MIT notice for MahsaNG_Desktop is in [LICENSE-MahsaNG_Desktop.txt](LICENSE-MahsaNG_Desktop.txt). NPV Tunnel is the property of its developers, and none of its artwork is included here.
