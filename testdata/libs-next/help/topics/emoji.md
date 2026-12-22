---
title: Emoji
topics: emoji, shortcodes, emoji picker, :shortcode:
section: Reference
order: 45
---
# Emoji

Type `:tada:` and get 🎉. Both clients turn emoji shortcodes into emoji while you type, and the WaypointMU Client also has an emoji picker. This works only in worlds whose text is UTF-8: anywhere else an emoji would reach the game as `?`.

## Shortcodes

A shortcode is a colon, a name and a colon: `:smile:`, `:thumbsup:`, `:+1:`, `:wave:`. The names are the ones GitHub, Slack and Discord use. To find one, use `/emoji` (below) or the picker's search.

In the WaypointMU Client's input bar:

* Type a colon and two letters (`:sm`) and a list of matching emoji opens. Up and Down choose, Tab or Enter put the emoji in, Escape closes the list.
* Type the closing colon of a shortcode (`:tada:`) and it becomes the emoji at once. Undo (Ctrl+Z, or Cmd+Z on a Mac) gives the text back.
* A colon at the very start of the line does not open the list: on most games `:waves` is how you pose, and Enter must send it.
* The colon must start a word, so code such as `&cmd me=$foo:bar` is left alone.

In wpmu, press Tab after a colon and two or more letters:

* One match (or a complete name) is replaced by the emoji.
* Several matches are completed as far as they agree; press Tab again to list them.

With "emojitype" on (below), wpmu also suggests as you type, like the WaypointMU Client: after a colon and two letters a list of up to eight emoji opens just above the input line, best matches first, then the ones you used lately. Up and Down choose, Tab or Enter put the emoji in place of what you typed (Enter does not send the line), and Escape closes the list and keeps your text. Typing on narrows the list; a space closes it. The list never opens at the start of a line or in a line that starts with `/`.

## Typed emoticons

Turn on "emojitype" and the faces you type become emoji when you type the space after them:

| You type | You get |
|---|---|
| `:)` or `:-)` | 🙂 |
| `:(` or `:-(` | 🙁 |
| `:D` or `:-D` | 😄 |
| `;)` or `;-)` | 😉 |
| `:P`, `:-P` or `:p` | 😛 |
| `:O` or `:o` | 😮 |
| `:/` | 😕 |
| `:'(` | 😢 |
| `:*` | 😘 |
| `<3` | ❤️ |
| `</3` | 💔 |

And a straight face, colon and bar, gives 😐.

* A face is converted only when it stands alone, with a space or the edge of the line on each side: `x:)` stays as it is.
* Never at the very start of a line (where `:` and `;` start a pose on many games), and never in a line that starts with `/`.
* A complete shortcode becomes its emoji as you type its closing colon: `:grinning:` gives 😀 (the same rules: on its own, not at the start of a line, not after `/`).
* Press Backspace straight after a conversion to get what you typed back.
* Only what you type is converted, when you type the space: pasted text, scripts, macros and the line you send are left alone.

It is off unless you turn it on:

| Client | Everywhere | One world |
|---|---|---|
| WaypointMU Client | Preferences, Input & editor, "Turn typed emoticons into emoji" | the world's settings |
| wpmu | `/set emojitype=on` | `/worldset <world> emojitype=on` |

## The picker

In wpmu, press **Ctrl+X** then **e** (or type `/emoji pick`) to open the picker, a box in the middle of the screen. Type to search; use the arrow keys to move, PgUp and PgDn to turn pages, Tab and Shift+Tab to change category, Enter to put the emoji at the cursor, and Escape to close it and go back to where you were. The line at the bottom shows the selected emoji, its shortcode and its name; the top line says whether emojitype is on. Recent holds what you picked this session, and Auto lists every face emojitype converts. To use another key, bind `/emoji pick` to it with [[/bind]].

The terminal picker shows only emoji every common terminal font draws in one cell: single characters up to Unicode emoji 13.0. Flags, joined sequences (families, professions with a skin tone) and symbols that need a variation selector are left out; shortcodes and Tab still reach them. `/set emoji_max_version=15.1` shows newer emoji if your font has them, and `/set emoji_picker_all=on` shows everything.

The smiley button at the end of the WaypointMU Client's input bar opens its picker:

* a search box (names, shortcodes and keywords: "party", "cat", "heart");
* the categories, and a row of the emoji you used recently;
* a skin-tone choice for the emoji that have one; it is remembered.

Click an emoji to put it at the cursor. Hold Shift while clicking to keep the picker open.

## Only what you type

Emoji are added only while you type in the input bar. Nothing is changed when a line is sent: text from scripts, macros, `/send`, recalled history, a pasted block or the multi-line editor is sent exactly as it is. A `:smile:` you did not convert is sent as `:smile:`.

## When a world is not UTF-8

A world is UTF-8 unless its encoding setting says otherwise (for example latin1), or the game picks another character set when you connect. In a world that is not UTF-8 the picker button is greyed out (its tooltip says why), the list never opens and shortcodes stay as you typed them. The Home tab is always UTF-8.

## Turning it off

| Client | Everywhere | One world |
|---|---|---|
| WaypointMU Client | Preferences, Input & editor, "Emoji shortcodes and picker" | the world's settings, "Emoji" |
| wpmu | `/set emoji=off` | `/worldset <world> emoji=off` |

A world's own setting wins over the global one.

## Where the names come from

The shortcode list is GitHub's gemoji table (MIT licence), built into both clients.

## See also

[[/emoji]], [[Worlds]], [[/worldset]], [[keys]]
