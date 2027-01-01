# NPVT Opener

A Mac app that opens NPV Tunnel `.npvt` files and connects to the servers in them.
It is unofficial and not connected to NPV Tunnel's developers.

- Open a file by double-clicking it, dropping it on the window, or with the **+** button.
- **Ping all** tests the servers. The round power button connects and disconnects.
- The dark green look is modelled on NPV Tunnel. The icon is original, and no NPV
  Tunnel artwork is included.
- Connecting sets the macOS system proxy, so no admin rights are needed. Apps that
  ignore the system proxy are not covered. Your earlier settings are put back on
  disconnect, on quit, or at the next launch after a crash.
- Server details stay hidden, as the file's creator intended. Only names are shown.
- Files that have expired, or are locked to a device or password, are refused. NPV
  Tunnel does not document these fields, so this is a best effort.
- It has been tested with generated files, not yet with files exported by NPV Tunnel.
- Only servers that run on Xray work (VLESS, VMess, Trojan, Shadowsocks and so on).
  SSH entries and `.npvs` files are not supported.

## Build

Needs Go and the Xcode command line tools. `/tmp/build` can be any existing folder.

    bash packaging/package.sh . /tmp/build NPVT-Opener.dmg

## License

AGPL-3.0 (see `LICENSE`). The file reader comes from
[Pantegnos](https://github.com/FrontierTM/Pantegnos) (AGPL-3.0). The connection engine
is adapted from [MahsaNG_Desktop](https://github.com/bhdrnmatin/MahsaNG_Desktop) (MIT,
see `LICENSE-MahsaNG_Desktop.txt`).
