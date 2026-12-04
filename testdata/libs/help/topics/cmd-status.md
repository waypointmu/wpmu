---
title: /status_add and the status commands
topics: /status_add, /status_rm, /status_edit, /status_clear
section: Commands
order: 100
---
# /status_add and the status commands

Change the fields of the status line: add a field that shows a variable, move or restyle a field, remove one.

## Usage

```
/status_add [-rN] [-A[field] | -B[field]] [-sN] [-x] [-c] field...
/status_rm [-rN] name
/status_edit [-rN] field
/status_clear -rN
```

A field is written `name[:width[:attrs]]`.

## Options

| Option | Meaning |
|---|---|
| `-rN` | the status row, from 0 (the top row, the default) to 5 |
| `-A` | add after the last field; `-Afield` after that field (the default is `-A`) |
| `-B` | add before the first field; `-Bfield` before that field |
| `-sN` | put N columns of padding between the new fields and their neighbour (default 1) |
| `-x` | skip a field that is already there |
| `-c` | clear the row first |

## Fields

| Field | Shows |
|---|---|
| `hp` | the value of the variable `hp`, updated when it changes |
| `"text"` | the text itself |
| `@world` and the other `@` names | something the client knows: `@more`, `@world`, `@read`, `@active`, `@log`, `@mail`, `@clock` |
| `:3` (no name) | three columns of padding |

The width is a number of columns; a negative width right-aligns the value. A field without a width takes the space the others leave, and each row may have only one of those. The attributes colour the value, as in [[Display attributes and colours]].

## Examples

```
/set status_height=2
/status_add -r1 hp:5 mp:5
/status_add -r1 -Ahp "HP":2
/echo $[status_fields(1)]
/status_edit hp:6:Cred
/status_rm mp
/echo $[status_fields(1)]
/status_add -A@world zone:12
/status_clear -r1
```

```
hp:5 :1 "HP" mp:5
hp:6:Cred :1 "HP"
```

## Details

* Fields given together are added side by side; only the gap to the existing fields is padded (`-s`), and a row that was empty gets no padding at all. To space them, add padding fields yourself: `/status_add foo:4 :1 bar:4`.
* `/status_rm` removes the first field with that name (searching every row unless `-r` says which), together with padding next to it. `STATUS_RM: hp: no such field` if there is none.
* `/status_edit` replaces the first field with that name with the new definition, keeping its place.
* `/status_clear` needs `-r`; without it, it does nothing and returns 0.
* `%status_height` sets how many rows are shown (1 by default). Fields on rows beyond it are kept but not drawn.
* The library's `/status_defaults` puts back the standard fields, and `status_fields(row)` returns a row's definition ([[Screen and status functions]]).
* A field's text comes from the variable `status_var_name` (or `status_int_name` for an `@` field) when it is set, as an expression; otherwise the variable itself. `status_attr_var_name` and `status_attr_int_name` add attributes, and `%status_pad` is the character used for padding.
* All four return 1 on success and 0 on failure.
* **wpmu** draws the rows between the output and the input window. **The WaypointMU Client** shows the fields of every row in its status bar, after its own items (it leaves out `@world`, `@more`, `@active` and `@clock`, which the bar shows itself).

## Compatibility

TinyFugue-compatible in wpmu.

## See also

[[The status line]], [[Screen and status functions]], [[Special variables]], [[Display attributes and colours]]
