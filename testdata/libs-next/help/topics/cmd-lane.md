---
title: /lane, /allow and /deny
topics: /lane, /allow, /deny, lanes
section: Commands
order: 100
since: wpmu 0.5.0, waypointmu-client 0.5.0
---
# /lane, /allow and /deny

Show the trust ranks of scripts, and change what a rank may do.

## Usage

```
/lane
/lane -r<rank> [-p'<glob>'] [-source=a,b] name
/lane -seal | -c lane | -w name
/allow lane permission...
/deny lane permission...
```

## Example

```
/lane
% system rank 100
% admin rank 80
% user rank 20
% untrusted rank 0
```

## Details

* Your own typing and startup files run as `user`. Packages and text from a server or a link run as `untrusted`.
* `/lane -c name` lists what a rank may do and which rule says so; `/lane -w name` says who owns a macro.
* Ranks can only be declared, and `/allow` used, by rules of the system, an administrator or the client's own policy. You may
  `/deny` your own rank, which only restricts it, and `/deny untrusted`.
* A refusal reads `permission denied: <who> needs the "<cap>" permission` and changes nothing.

## Compatibility

Not in TinyFugue.

## See also

[[Script security]], [[/protect and /lockset]], [[/grant and /export]], [[/restrict]]
