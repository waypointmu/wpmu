# mudlet-lua: notices

This folder is Mudlet's Lua library, copied **unmodified** from the Mudlet source tree for use by
WaypointMU clients (waypointmu ruling R5).

| | |
|---|---|
| Upstream | Mudlet, https://github.com/Mudlet/Mudlet |
| Release tag | `Mudlet-4.22.0` (commit `eff918604d141a75d19a3977d746195d70347dd3`) |
| Copied from | `src/mudlet-lua/lua/` (as `lua/`), `src/mudlet-lua/CONTRIBS`, `src/mudlet-lua/README.md`, `COPYING`, `translations/lua/mudlet-lua.json` (as `translations/lua/mudlet-lua.json`: the English texts `loadTranslations` reads, Adjustable.Container's menus among them) |
| Licence | GNU General Public License, version 2 or (at your option) any later version; see `COPYING` |

Copyright: the Mudlet developers and contributors (see `CONTRIBS` and the Mudlet repository
history). WaypointMU is GPL-3.0-or-later, which this library's licence permits.

## Third-party files inside the library

| File | Author | Licence |
|---|---|---|
| `lua/3rdparty/Inspect.lua` | Enrique García Cota (inspect.lua 3.1.0) | MIT, text in the file's `_LICENSE` field |
| `lua/utf8_filenames.lua` | Egor Skriptunoff, Vadim Peretokin, Stephen Lyons | MIT, text at the end of the file |
| `lua/TableUtils.lua` (the `spairs` comparison) | adapted by Mudlet from inspect.lua, Enrique García Cota | MIT, noted in the file |

## Our differences

None of these files is edited. WaypointMU supplies the functions Mudlet implements in C++ as Go
wrappers over its own Client API, and loads its own overlay after `lua/LuaGlobal.lua`; both live in
the waypointmu repository (`lang/lua/mudlet`), not here.
