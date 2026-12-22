---
title: Installing wpmu
topics: install, installing, install-gtf
section: Start here
order: 20
only: tui
---
# Installing wpmu

wpmu is one program plus its script libraries. There are two installers: **WayPointMU-Setup**, one file with a graphical wizard (double-click it), a text wizard (run it in a terminal) or no questions (`--yes`), which installs wpmu, the desktop client and the signed libraries and manages the whole install for you (download it from the [WaypointMU installer releases](https://github.com/waypointmu/waypointmu-installer/releases), also for Linux); and a shell script that installs wpmu alone, described below. Both check what they download before installing anything.

## The shell script

```
U=https://raw.githubusercontent.com/waypointmu/wpmu/main/install.sh
curl -fsSL $U | sh
curl -fsSL $U | sh -s -- --global
```

The first line installs for you alone and needs no special rights. The second installs for everyone on the machine and uses `sudo` when it has to.

| | just you (default) | `--global` |
|---|---|---|
| program | `~/bin/wpmu` | `/usr/local/bin/wpmu` |
| library | `~/lib/wpmu` | `/usr/local/lib/wpmu` |
| your own files | `~/.wpmu` | `~/.wpmu` for each user |

The installer asks where to put things and whether wpmu should look for updates once a day. Every question has a switch, so it also runs without asking: `--user`, `--global`, `--prefix DIR`, `--bindir DIR`, `--libdir DIR`, `--update-check` or `--no-update-check`, `--channel stable` or `--channel prerelease`, `--version X`, `--yes` and `--uninstall`.

It picks the release file for your operating system and processor (Linux, FreeBSD and macOS; 64-bit Intel and 64-bit ARM), compares its SHA-256 checksum with the one published with the release, and refuses to install anything it cannot verify. It replaces the program in one step, so it is safe to run while wpmu is running. Running it again upgrades; an up-to-date install is left alone. `--uninstall` removes the program and library but never `~/.wpmu`.

Make sure the folder with the program (`~/bin` for a personal install) is on your `PATH`, then type `wpmu`.

## Windows

The installer is for Linux, FreeBSD and macOS. On Windows (10 version 1703 or later, or 11), download `wpmu-VERSION-windows-amd64.zip` (or `-arm64`) from the release page, check it against the release's `SHA256SUMS`, and unpack it anywhere: `bin\wpmu.exe` is the program and `lib\wpmu` next to it holds the libraries, so it works offline. Run it in Windows Terminal or a console window. Without the bundled libraries, wpmu offers on first start to download them into `%APPDATA%\WaypointMU\libs`. There is no installer program (MSI) yet, and `/update` only tells you about a new version: unpack the new zip over the old folder. `/restart` and `/suspend` are not available on Windows.

## Packages and Homebrew

Releases also include `.deb` and `.rpm` packages, and there is a Homebrew formula:

```
sudo apt install ./wpmu_VERSION_amd64.deb
sudo dnf install ./wpmu-VERSION-1.x86_64.rpm
brew install itsnotyoutoday/tap/wpmu
```

A package manager owns the files it installs. For those, `/update` only tells you whether a newer version exists and which command to run (`brew upgrade wpmu`, `sudo apt install --only-upgrade wpmu`). See [[Updating wpmu]].

## Where wpmu finds its libraries

wpmu's own scripts are one copy that matches the program's version, looked for in `$WPMU_LIBDIR`, then next to the program (`../lib/wpmu`), then `~/.wpmu/lib/wpmu`, `~/lib/wpmu`, `/usr/local/lib/wpmu` and `/usr/lib/wpmu`; a folder that says it is another version is skipped. The signed libraries (TinyFugue's library, the help and the optional ones) are packages in `~/.wpmu/pkgs`, or in the machine's shared folder for a global install; the installers offer to download them, and otherwise wpmu offers at first start (`wpmu --fetch-libs` does it from a shell). `wpmu --paths` lists every place wpmu looks and which one it uses, and `wpmu --libs` says where each library is found. The option `-L<dir>` names a folder to use as the TinyFugue library instead (see [[Command line and environment]]).

See also: [[First run]], [[Updating wpmu]], [[Files and folders]].
