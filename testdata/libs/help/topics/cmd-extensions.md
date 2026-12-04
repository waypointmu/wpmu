---
title: /extensions
topics: /extensions
section: Commands
order: 100
---
# /extensions

See and switch the client extensions: the parts of WaypointMU written as scripts and installed as libraries, such as the CMCP screen (`cmcp-0.2`) and the widget toolkit it draws with (`wpmu-ui`). Both clients have it; the WaypointMU Client also shows the extensions in Preferences, Extensions.

## Usage

```
/extensions [list]
/extensions on|off id [-g]
/extensions default id
/extensions reload id
/extensions dev id folder
/extensions dev id off
```

## Subcommands

| Subcommand | Does |
|---|---|
| `list` (or nothing) | Each extension: version, on or off in this world, whether it is running, whether it is signed, the folder it loads from, and the permissions it holds here. |
| `on id`, `off id` | Switch it for the current world. With `-g`, or with no world in front, switch it for every world. Also `enable`, `disable`. |
| `default id` | Drop the current world's own switch, so it follows the every-world one again. |
| `reload id` | Stop and start it, for example after editing a development copy. |
| `dev id folder` | Load it from a folder of your own instead of the installed copy. |
| `dev id off` | Go back to the installed copy. |

## Examples

No CMCP screen in one world:

```
/extensions off cmcp-0.2
% cmcp-0.2 is off in mymud. No CMCP screen there until it is on again.
```

And back to the usual setting:

```
/extensions default cmcp-0.2
% cmcp-0.2 follows the global switch in mymud.
```

## Details

* An extension is on unless switched off; a world's own switch beats the every-world one.
* The switches are kept in `extensions.json` in your data folder (`~/.wpmu`), shared by both clients, so they last between runs.
* Installed extensions come from the WaypointMU library releases and are signed. A development folder is not checked or signed, and `/extensions` marks it `DEVELOPMENT (unsigned)` while it is in use.
* An extension that is not installed is listed with how to get it; see [[Libraries]].

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[Extensions]], [[CMCP console protocol]], [[Libraries]], [[/package]], [[/scripts]]
