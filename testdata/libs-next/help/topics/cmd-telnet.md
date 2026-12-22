---
title: /telnet
topics: /telnet
section: Commands
order: 100
---
# /telnet

Connects to any host and port as a plain telnet session, with the login handling for `login:` and `password:` prompts.

## Usage

```
/telnet host [port]
```

The port defaults to 23.

## Examples

```
/telnet library.example.org
/telnet bbs.example.org 2323
/listworlds -c
```

```
/test addworld("library.example.org,23", "telnet",
  "library.example.org", "23")
/test addworld("bbs.example.org,2323", "telnet",
  "bbs.example.org", "2323")
```

(Each `/test` is one line on screen.)

## Details

* `/telnet` defines a world of type `telnet` named `host,port` and connects to it. The world stays defined after the connection ends, so [[/saveworld]] will save it unless you [[/unworld and /purgeworld|/unworld]] it.
* A `telnet` world shows unfinished lines as prompts (`%lp` is on) and hides your typing after a `password:` prompt until you send it.
* The client works a line at a time. Programs on the other end that need single keystrokes or draw full screens will not work well.
* It is a library macro; it returns what `/connect` returns.

## Compatibility

TinyFugue-compatible.

## See also

[[/addtiny and the other world shortcuts]], [[/connect]], [[Prompts]], [[Telnet and game protocols]]
