---
title: The status line
topics: status, status fields, %status_fields, status_fields, visual bar, visual line, status bar, status line, status_line, status area
section: Scripting language
order: 170
---
# The status line

The status line is the bar between the output and the input in wpmu. It is made of **fields**: the world in front, the pager state,
activity in other worlds, the clock, and anything you add, such as your hit points from a variable. Scripts define the fields; the
client draws them and keeps them up to date.

```
/set hp=100
/status_add -A@world hp:8
```

adds a field showing `%hp`, eight columns wide, after the world name. Change `%hp` and the field changes with it.

The WaypointMU Client shows the fields in its own status bar: see "In each client" below.

## Fields

A field is written `name[:width[:attributes]]`:

| field | shows |
|---|---|
| `@name` | an internal field: `@more`, `@world`, `@read`, `@active`, `@log`, `@mail` or `@clock` |
| `name` | the value of the variable `%name` |
| `"text"` | the text itself, never changing (`'text'` and `` `text` `` work too) |
| no name, just `:width` | blank padding |

The width is in columns. A width with a minus sign (`hp:-6`) puts the value at the right of its space. A field with no width takes
whatever is left over; only one field per row may do that, and it is usually `@world`. The attributes ([[Display attributes and
colours]]) style the field's value: `@clock:5:Cyellow`.

Values longer than the width are cut; shorter ones are filled with the first character of `%status_pad` (`_` by default, set it to
a space for a cleaner look). `%status_attr` styles the whole row.

## The standard fields

The library sets these up at start-up (`/status_defaults` puts them back):

```
@more:8:Br :1 @world :1 @read:6 :1 @active:11 :1 @log:5 :1
@mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5
```

| field | shows |
|---|---|
| `@more` | `More` and the number of lines the pager holds, `LIMIT ON` while `/limit` is active, or blank |
| `@world` | the name of the world in front (`!` before it when its connection is closed), or `(no world)` |
| `@read` | `(Read)` while a script waits in `read()` for a line from you |
| `@active` | `(Active: n)`: how many background worlds have unseen text |
| `@log` | `(Log)` while a log file is open |
| `@mail` | `(Mail)` when there is new mail ([[Mail checking]]) |
| `insert` | `(Over)` in overtype mode, blank in insert mode |
| `kbnum` | the repeat count you are typing with Esc and digits |
| `@clock` | the time, in the format `%clock_format` (`%H:%M`); `/clock off` removes it, `/clock %H:%M:%S` changes it |

## Changing the fields

```
/status_add -A@world hp:8         add after @world
/status_add -B@clock "HP" hp:4    add before @clock
/status_rm hp                     remove a field
/status_edit @clock:8:Cyellow     change a field in place
/status_clear                     remove them all
/status_defaults                  the standard set again
```

`/status_add` puts a one-column gap between the new field and its neighbour (`-s` changes the gap, `-s0` removes it), `-x` refuses
a field that is already there, `-c` clears the row first, and `-r` picks a row. [[/status_add and the status commands]] has every
option.

`status_fields()` returns a row's definition, and `status_width("@world")` the width a field gets: [[Screen and status functions]].

```
/status_save normal               keep the current definition
/status_restore normal            and bring it back later
```

## Formatting a field

A variable field shows its variable as it is, unless a format variable exists. `%status_var_name` (for a variable field) and
`%status_int_name` (for an internal one) hold an **expression** whose result is shown instead:

```
/set status_var_hp=strcat("HP:", hp)
/set status_int_clock=ftime("%H:%M:%S")
```

`%status_attr_var_name` and `%status_attr_int_name` hold attributes for the field, so a script can colour it as the value changes:

```
/def -t"You are badly hurt*" hurt = /set status_attr_var_hp=Cred
```

A field is redrawn when its variable or format variables change. An expression that fails is reported once, not on every redraw.
The library's `status_std_int_*` variables keep the standard formats, which `/status_defaults` copies back.

## More than one row

`%status_height` (1 to 6) sets how many rows the status area has; `-r1` on `/status_add` adds to the second row. Defining row 0 by
assigning `%status_fields` directly still works but prints a warning (turn it off with `/set warn_status=off`); use the commands.

## In each client

* **wpmu** draws the first row at the bottom of the screen, above the input, whenever the screen is in visual mode. It draws one row
  even if `%status_height` is larger; `%status_height` 0 hides the status line. Alerts (activity in a background world, a trigger
  there) show over it for `%alert_time` seconds in `%alert_attr`. See [[Screen, paging and scrolling]] and [[client]].
* **The WaypointMU Client** has a status bar at the bottom of its window with its own items: the world and its connection, activity
  in other tabs, a `--More--` marker while output is paused, and the clock. After those it shows the language's status fields, of
  every row, in order: what `/status_add` added, variables and literal text, kept up to date as they change. The `@world`, `@more`,
  `@active` and `@clock` fields are left out, because the bar shows those itself, and so is a field with nothing to show.

## Compatibility

The field syntax, the commands and the format variables are TinyFugue-compatible. wpmu draws only the first status row.

## See also

[[/status_add and the status commands]], [[Screen and status functions]], [[Screen, paging and scrolling]], [[Special variables]],
[[client]]
