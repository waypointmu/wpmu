---
title: /emojitype
topics: /emojitype
section: Commands
order: 100
---
# /emojitype

Turn typed faces such as `:)` into emoji as you type, or stop doing so. It is on unless you turn it off: `/set emojitype=off` in your startup file.

## Usage

```
/emojitype            say whether it is on
/emojitype on
/emojitype off
```

## Details

* It is off until you turn it on. `/emojitype on` is `/set emojitype=on`; put that in your startup file to keep it.
* A world's own setting wins: `/worldset <world> emojitype=on`.
* It converts only in a world whose text is UTF-8, and says so when it cannot.
* Which faces are converted, and how to take one back, is in [[Emoji]].

## See also

[[Emoji]], [[/emoji]], [[/worldset]]
