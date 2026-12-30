---
title: /interop, /offer and /unoffer
topics: /interop, /offer, /unoffer
section: Commands
order: 100
---
# /interop, /offer and /unoffer

Work with the client's other script languages.

## Usage

```
/interop [-v<var>] <lang> <code>
/offer name...
/unoffer name...
```

## Details

* `/interop` runs `code` in another language, for example `lua`. With `-v` the result is kept in `var`. It needs permission to use that language. This client does not connect a language to `/interop` yet, so it says "no interpreter for ..."; use [[/lua]] to run Lua.
* `/offer` lets the other languages call the macro `name`. `/unoffer` takes that back.

## Examples

```
/def greet = /echo hello %*
/offer greet
```

## Compatibility

An addition of the script engine. TinyFugue has no such command.

## See also

[[/def]], [[/lua]]
