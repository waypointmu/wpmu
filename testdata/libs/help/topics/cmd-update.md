---
title: /update
topics: /update
section: Commands
order: 100
only: gui
---
# /update

Looks for a newer release of the WaypointMU Client, and installs it. The same things are in **Settings > General > Updates**.

## Usage

```
/update                  look for an update (also /update check)
/update install          download the newest release, check it, put it
                         in place
/update status           the version, the channel, what was found last
/update channel stable|prerelease
/update auto on|off      look for an update once a day by itself
```

## Details

* **Stable** is the final releases only; **prerelease** (the default while WaypointMU is young) includes the alphas and betas.
* `/update install` only puts the new version beside the running one. Nothing changes until you **/restart**.
* The download is checked before anything is replaced: its checksum, the signature Apple's notarization requires, and
  that it was signed by WaypointMU's developer. A download that fails a check is thrown away and the running copy is left alone.
* On a Mac the new version replaces the old one in place; the old one is kept as `WaypointMU-previous.app` until the next update.

## See also

[[/restart]], [[/version and /ver]]
