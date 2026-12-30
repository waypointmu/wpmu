---
title: /script
topics: /script
section: Commands
order: 100
---
# /script

Look after the script files that are loaded.

## Usage

```
/script list
/script info|stop|resume|unload|reload file
/script safe
/script budget file|lane:name key=value...
```

## Details

* `list` (the default) shows each loaded file and whether it is running or stopped.
* `stop` and `resume` turn a file's triggers, timers and hooks off and on again.
* `unload` and `reload` remove the file, or remove it and load it again.
* `safe` lists the files that were not loaded because the client started in safe mode.
* `budget` limits what a file may use. The keys are `time`, `statements`, `depth`, `timers`, `processes` and `callbacks`.

## Examples

```
/script list
/script stop mytriggers.tf
/script resume mytriggers.tf
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/load]], [[/unload]], [[/profile]]
