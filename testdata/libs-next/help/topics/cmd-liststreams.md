---
title: /liststreams
topics: /liststreams
section: Commands
order: 100
---
# /liststreams

List the files and pipes your scripts have open with `tfopen()`.

## Usage

```
/liststreams
```

## Examples

```
/test h := tfopen("notes.txt", "r")
/liststreams
HANDLE MODE FLUSH NAME
     1   r        notes.txt
```

With nothing open:

```
/liststreams
% No open streams.
```

## Details

* One line per stream, in handle order: the handle number `tfopen()` returned, the mode (`r` read, `w` write, `a` append), whether each write is flushed at once (`on` or `off`, shown for streams you write to), and the name the stream was opened with.
* The three standard streams (`tfin`, `tfout`, `tferr`) are not listed.
* `/liststreams` returns the number of streams listed, 0 when there are none.
* Close a stream you no longer need with `tfclose(handle)`.

## Compatibility

TinyFugue-compatible.

## See also

[[File and stream functions]], [[Files and streams]]
