---
title: /fetch_libs
topics: /fetch_libs
section: Commands
order: 100
---
# /fetch_libs

Download the script libraries the client needs and has not got yet, and start using them at once. wpmu has the same command, and also `wpmu --fetch-libs` from a shell.

## Usage

```
/fetch_libs [--all | library...]
```

With no library named, it fetches what the client needs to start (tf-lib and cairn-tf). `--all` also fetches the libraries that are only offered when first needed, and a library name fetches just that one.
<!-- tui -->
In wpmu, `-y` (or `--yes`) goes ahead without asking: without it, `/fetch_libs` only says what is missing and what would be downloaded.
<!-- end -->

## Examples

```
/fetch_libs
% Looking for missing libraries in the WaypointMU registry...
% Installed tf-lib 5.0.8 (GPL-3.0-or-later) in /Users/me/.wpmu/libs/...
```

When everything is there:

```
/fetch_libs
% Looking for missing libraries in the WaypointMU registry...
% Every library is installed.
```

## Details

* They go into `libs` in your data folder (`~/.wpmu/libs`), shared with wpmu: a library either program downloaded serves both.
* Running `/fetch_libs` also forgets an earlier "Not now" at the first-run library question. The same download is offered from the Tools menu (Libraries).
* `wpmu --fetch-libs` does the same from a shell (add `--yes` to skip the question); `wpmu --libs` lists what is installed.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[Libraries]], [[Troubleshooting]], [[install]]
