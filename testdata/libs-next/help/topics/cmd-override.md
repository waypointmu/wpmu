---
title: /override
topics: /override
section: Commands
order: 100
since: wpmu 0.3.0
---
# /override

Start your own copy of one file of an installed library, so you can change it without losing the change when the library is updated.

## Usage

```
/override library/file     copy the installed file for you to edit
/override                  list your overrides
/override -l               the same
```

## Examples

```
/override tf-lib/bind.tf
% Copied /usr/local/share/waypointmu/libs/tf-lib/bind.tf to
% /home/me/.wpmu/lib/tf-lib/bind.tf.
% Edit it there; it is loaded instead of the installed file from the
% next start (or /load bind.tf).
```

## Details

* The copy goes to `lib/<library>/<file>` in your data folder, where it is found before the installed file. Typing the command again for a file you already copied only says so.
* The client remembers which version you copied. When a library update changes the file you copied, the client tells you at start (and `/override` marks it), so you can merge the change by hand.
* A file name that the library does not have prints `override: library has no file name` and returns 0. A library that is not installed is refused too. The listing says `replaces` for a file that hides a library's file and `adds` for a file the library does not have.
* `/paths` shows which copy of every file is used.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/paths]], [[/lib]], [[Libraries]]
