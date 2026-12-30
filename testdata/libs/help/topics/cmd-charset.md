---
title: /charset
topics: /charset
section: Commands
order: 100
---
# /charset

Show the charset the world in front uses and how it was found, or change it for this connection.

## Usage

```
/charset              show the charset and how it was found
/charset name         use this charset for this connection
/charset auto         find it out again (negotiation, then the text)
/charset -w name      also save it as the world's Encoding setting
                      (-w auto: back to Auto)
/charset -l           list the charset names
```

## Details

* How it was found is one of: negotiated with the game (telnet CHARSET), detected from the text, the world's setting, chosen for this
  connection, or default (UTF-8, nothing found out yet).
* A charset set with `/charset name` lasts until the connection ends; the next connection starts from the world's setting.
* A charset you choose is also the one the client prefers if the game later asks (CHARSET) and offers it.
* Names are matched in any case, with their usual aliases: `latin1`, `cp1252`, `cp437`, `utf8`, `big5`, `koi8-r`...
* A game that asks for a character set before its login screen ("3. KOI-8R ... Enter Charset:") is answered at connect, and the
  connection set to match (UTF-8 if offered, else KOI8-R, else GBK). A world whose Encoding you set is only answered with that one.
  `/set wpmu_charset_menu=off` in your startup file turns this off.

## See also

[[Characters and encodings]], [[Connecting]]
