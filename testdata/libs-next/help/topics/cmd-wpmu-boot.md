---
title: /wpmu_boot and /ext
topics: /wpmu_boot, /ext, activate-enabled
section: Commands
order: 100
---
# /wpmu_boot and /ext

The client's own start-up steps, which cairn-tf's start-up runs in order ([[How the clients start]]). You rarely type these; they are
listed so a custom standard library (`--stdlib`) can use them.

## Usage

```
/wpmu_boot worlds|startup|restore|done|status
/ext activate-enabled
```

| command | step |
|---|---|
| `/wpmu_boot worlds` | load the saved worlds (step 5) |
| `/wpmu_boot startup` | run your startup files (step 6) |
| `/ext activate-enabled` | start the extensions that run for the whole client, and enabled modules (step 7). Today extensions start per world, so this has nothing to start yet |
| `/wpmu_boot restore` | connect the worlds that connect at start (step 7) |
| `/wpmu_boot done` | the end of the start: runs the `WPMU_BOOT_DONE` hook |
| `/wpmu_boot status` | the start mode, the entry point, and the steps that have run |

## Details

* Each step runs once; a second call does nothing.
* If the start-up stops before the end (an error in a library, or a custom one that leaves steps out), the client runs the remaining
  steps itself as soon as nothing is waiting for an answer or a download, and says so.
* In safe mode only `/wpmu_boot worlds` does anything; `--no-ext` leaves out `/ext activate-enabled` and `/wpmu_boot restore`.
* Extensions are listed and switched with [[/extensions]].

## Compatibility

Not TinyFugue commands: WaypointMU additions.

## See also

[[How the clients start]], [[/lib]], [[/extensions]]
