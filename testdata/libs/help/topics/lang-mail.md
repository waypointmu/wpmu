---
title: Mail checking
topics: mail, mail check, mail checking
section: Scripting language
order: 260
---
# Mail checking

On Unix-like systems, local mail for your account is delivered to a mailbox file. The scripting language can tell you whether that file
holds unread mail, so a status line can show `(Mail)` while you play. This is about system mail on the machine where the client runs, not
mail inside a game (that is the game's own `@mail` or `mail` command).

## Telling the language where your mail is

| Variable | Meaning |
|---|---|
| `%MAIL` | your mailbox file; usually set by your system when you log in |
| `%TFMAILPATH` | several mailbox files separated by spaces; when set, it is used instead of `%MAIL` |
| `%maildelay` | how often mail should be checked; 0 turns mail checking off (default one minute) |

In `%TFMAILPATH` a backslash before a space keeps the space as part of a file name. A name starting with `~/` is in your home folder.

```
/set TFMAILPATH=~/Mail/inbox /var/mail/me
```

## Checking for mail

`nmail()` returns how many of the mailbox files hold unread mail. A file counts as unread when it has been changed since it was last read.
The very first look at a file cannot tell, so a mailbox that already had mail when the client started does not count until new mail
arrives.

```
/if (nmail()) /echo You have mail.%; /endif
```

With `%maildelay` set to 0, `nmail()` always returns 0.

## The (Mail) indicator

The standard status line includes a `@mail` field, worked out from `nmail()` whenever the status line is drawn:

| Unread mailboxes | Field shows |
|---|---|
| none | nothing |
| one | `(Mail)` |
| more than one | `Mail` and the number |

You can move or remove the field like any other; see [[The status line]] and [[/status_add and the status commands]]. To change what it
shows, set `%status_int_mail` to an expression of your own.

## Being told when mail arrives

In TinyFugue the client checks the mailbox every `%maildelay` and fires the `MAIL` hook, with the file name, when new mail appears. The
WaypointMU clients do not check in the background, so the `MAIL` hook never fires. A timer gives you the same effect:

```
/def -i mailwatch = \
  /if (nmail() > mailseen) /echo -A New mail!%; /endif%; \
  /set mailseen=$[nmail()]
/set mailseen=0
/repeat -60 i /mailwatch
```

`/echo -A` shows the message as an alert (see [[Files and streams]]); see [[Timers and processes]] for `/repeat`.

## Where it works

Mail checking reads files on the computer running the client, so it is useful mainly with wpmu on a Unix-like system that receives local
mail. On Windows, and on most desktop computers today, there is no mailbox file and `nmail()` returns 0.

## Compatibility

`nmail()`, `%MAIL`, `%TFMAILPATH`, `%maildelay` and the `@mail` status field are TinyFugue-compatible. The background check and the `MAIL`
hook are not supported.

## See also

[[System functions]], [[The status line]], [[Hooks]], [[Timers and processes]]
