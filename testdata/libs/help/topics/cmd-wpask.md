---
title: /wpask
topics: /wpask
section: Commands
order: 100
---
# /wpask

Ask a yes or no question, the way the client asks its own: in wpmu as a line in the output answered with one key, in the WaypointMU
Client as a dialog. When it is answered, a macro runs with `y` or `n`.

## Usage

```
/wpask [-c<macro>] [-d<y|n>] [-t<title>] <question>
```

| option | what it does |
|---|---|
| `-c<macro>` | the macro to run with the answer, `y` or `n` |
| `-d<y\|n>` | the answer Enter gives in wpmu (default `n`) |
| `-t<title>` | a title; write `_` for a space |

## Examples

```
/def -i tidy_answer = /if ({1} =~ "y") /purge -mglob tmp_*%; /endif
/wpask -ctidy_answer -dn -tTidy_up Remove the temporary macros?
```

In wpmu:

```
% Tidy up:
% Remove the temporary macros? [y/N] (one key)
```

## Details

* The question does not stop anything: the macro runs later, when the answer comes. Several questions wait in turn.
* In wpmu, `y` and `n` answer, Enter gives the default, Esc means no; any other key goes to the input line and the question stays.
* In the WaypointMU Client, closing the dialog means no.
* Where no one can answer (`wpmu --headless`), the default is taken at once.

## Compatibility

Not a TinyFugue command: a WaypointMU addition.

## See also

[[/lib]], [[How the clients start]]
