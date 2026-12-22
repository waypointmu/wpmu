---
title: Functions
topics: functions, function, builtin functions, function list
section: Functions
order: 1
---
# Functions

A function is a builtin you call inside an expression to compute a value: `strlen("abc")` is 3. You can call one anywhere an
expression is allowed: inside `$[...]`, in the condition of `/if` and `/while`, and after `/test`. To call a function only for what
it does, and ignore its value, use `/test`:

```
/echo The word has $[strlen("lantern")] letters.
/test tfwrite("written by a function")
```

Output:

```
The word has 7 letters.
written by a function
```

Arguments are expressions separated by commas. A function given too few or too many arguments is an error, as is a name that is not
a function. A macro can also be called like a function: each argument becomes one positional parameter (`%1`, `%2`...) and the
value the macro gives with `/result` is the function's value. With `/def double = /result {1} * 2`, `double(21)` is 42. See
[[Expressions]] and [[Macros]].

Most functions behave the same in both clients. A few belong to one client only, and a few are not supported by either; the list
below says so, and each category page explains the details.

## By category

* [[String functions]]: measuring, searching, cutting and building text.
* [[Math functions]]: arithmetic, logarithms, trigonometry and random numbers.
* [[Time functions]]: the clock, dates and idle times.
* [[Attribute functions]]: colours and other display attributes.
* [[Matching and evaluation functions]]: regular expressions, replacing, running text, printing and sending.
* [[Input line functions]]: reading and editing the line you type.
* [[File and stream functions]]: reading and writing files, programs and queues.
* [[World and connection functions]]: world definitions and connections.
* [[Screen and status functions]]: the screen size, paging and the status line.
* [[Protocol functions]]: GMCP, MSDP and MSSP game data.
* [[System functions]]: the computer and the session.
* [[Option parsing with getopts()]]: options for your own macros.

## Every function

| function | does | page |
|---|---|---|
| `abs()` | the value without its sign | [[Math functions]] |
| `acos()` | inverse cosine, in radians | [[Math functions]] |
| `addworld()` | define or redefine a world | [[World and connection functions]] |
| `ascii()` | the code of a character | [[String functions]] |
| `asin()` | inverse sine, in radians | [[Math functions]] |
| `atan()` | inverse tangent, in radians | [[Math functions]] |
| `atcp()` | send an ATCP message (not supported) | [[Protocol functions]] |
| `calllua()` | call a Lua function (not supported; use /lua) | [[Commands that are not supported]] |
| `char()` | the character with a code | [[String functions]] |
| `columns()` | the width of the screen | [[Screen and status functions]] |
| `cos()` | cosine of an angle in radians | [[Math functions]] |
| `cputime()` | a seconds counter for timing work | [[Time functions]] |
| `decode_ansi()` | remove terminal colour codes from text | [[Attribute functions]] |
| `decode_attr()` | read @{...} markers in text | [[Attribute functions]] |
| `echo()` | print text exactly, with attributes | [[Matching and evaluation functions]] |
| `encode_ansi()` | write attributes as terminal codes | [[Attribute functions]] |
| `encode_attr()` | write attributes as @{...} markers | [[Attribute functions]] |
| `eval()` | run text as commands | [[Matching and evaluation functions]] |
| `exp()` | e raised to a power | [[Math functions]] |
| `fake_recv()` | act as if a world sent a line | [[World and connection functions]] |
| `fg_world()` | the world in front | [[World and connection functions]] |
| `filename()` | expand ~ in a file name | [[File and stream functions]] |
| `ftime()` | format a time as text | [[Time functions]] |
| `fwrite()` | add a line to a file | [[File and stream functions]] |
| `gethostname()` | the computer's name | [[System functions]] |
| `getopts()` | parse options given to a macro | [[Option parsing with getopts()]] |
| `getpid()` | the process number | [[System functions]] |
| `gametype()` | the kind of game a world is | [[Game type]] |
| `gametype_info()` | where the game type came from, and how sure | [[Game type]] |
| `gmcp()` | send a GMCP message (wpmu) | [[Protocol functions]] |
| `gmcp_get()` | read a GMCP value (wpmu) | [[Protocol functions]] |
| `gmcp_has()` | whether GMCP data has arrived (wpmu) | [[Protocol functions]] |
| `gmcp_json()` | read GMCP data as JSON (wpmu) | [[Protocol functions]] |
| `gmcp_send()` | send a GMCP message in parts (wpmu) | [[Protocol functions]] |
| `idle()` | time since a key was pressed or a world spoke | [[Time functions]] |
| `is_connected()` | whether a world is connected | [[World and connection functions]] |
| `is_open()` | whether a world has an open socket | [[World and connection functions]] |
| `isatty()` | whether there is a terminal (always 0) | [[Screen and status functions]] |
| `kbcharback()` | position some characters back | [[Input line functions]] |
| `kbcharfwd()` | position some characters forward | [[Input line functions]] |
| `kbdel()` | delete from the cursor to a position | [[Input line functions]] |
| `kbgoto()` | move the cursor | [[Input line functions]] |
| `kbhead()` | input text before the cursor | [[Input line functions]] |
| `kblen()` | length of the input line | [[Input line functions]] |
| `kbmatch()` | a bracket's partner | [[Input line functions]] |
| `kbpoint()` | the cursor position | [[Input line functions]] |
| `kbtail()` | input text after the cursor | [[Input line functions]] |
| `kbwordleft()` | start of the word before the cursor | [[Input line functions]] |
| `kbwordright()` | end of the word after the cursor | [[Input line functions]] |
| `keycode()` | the characters a key sends | [[Input line functions]] |
| `lines()` | the height of the screen | [[Screen and status functions]] |
| `ln()` | natural logarithm | [[Math functions]] |
| `log()` | natural logarithm (same as ln) | [[Math functions]] |
| `log10()` | logarithm in base 10 | [[Math functions]] |
| `mktime()` | the time of a date | [[Time functions]] |
| `mod()` | remainder of a division | [[Math functions]] |
| `morepaused()` | whether output is paused | [[Screen and status functions]] |
| `morescroll()` | scroll the output | [[Screen and status functions]] |
| `moresize()` | lines held back by the pager | [[Screen and status functions]] |
| `msdp()` | send an MSDP command (wpmu) | [[Protocol functions]] |
| `msdp_get()` | read an MSDP variable (wpmu) | [[Protocol functions]] |
| `msdp_send()` | send an MSDP command in parts (wpmu) | [[Protocol functions]] |
| `mssp_get()` | read a server status entry (wpmu) | [[Protocol functions]] |
| `nactive()` | worlds or lines with unseen text | [[World and connection functions]] |
| `nlog()` | number of open logs | [[System functions]] |
| `nmail()` | mail files with unread mail | [[System functions]] |
| `nread()` | keyboard reads waiting (always 0) | [[World and connection functions]] |
| `option102()` | send on telnet option 102 (not supported) | [[Protocol functions]] |
| `pad()` | lay text out in columns | [[String functions]] |
| `pow()` | raise to a power | [[Math functions]] |
| `prompt()` | set the current prompt | [[Screen and status functions]] |
| `python()` | evaluate Python (not supported) | [[Commands that are not supported]] |
| `rand()` | a random integer | [[Math functions]] |
| `read()` | old keyboard read (returns empty) | [[Input line functions]] |
| `regmatch()` | match a regular expression | [[Matching and evaluation functions]] |
| `replace()` | replace text everywhere in a string | [[Matching and evaluation functions]] |
| `send()` | send a line to a world | [[Matching and evaluation functions]] |
| `sidle()` | time since you sent to a world | [[Time functions]] |
| `sin()` | sine of an angle in radians | [[Math functions]] |
| `sqrt()` | square root | [[Math functions]] |
| `status_fields()` | the fields of a status row | [[Screen and status functions]] |
| `status_width()` | the width of a status field | [[Screen and status functions]] |
| `strcat()` | join strings | [[String functions]] |
| `strchr()` | first of a set of characters | [[String functions]] |
| `strcmp()` | compare two strings | [[String functions]] |
| `strcmpattr()` | compare strings with attributes | [[Attribute functions]] |
| `strip_attr()` | remove attributes | [[Attribute functions]] |
| `strlen()` | length of a string | [[String functions]] |
| `strncmp()` | compare the start of two strings | [[String functions]] |
| `strrchr()` | last of a set of characters | [[String functions]] |
| `strrep()` | repeat a string | [[String functions]] |
| `strstr()` | find a string in another | [[String functions]] |
| `substitute()` | replace the line a trigger matched | [[Matching and evaluation functions]] |
| `substr()` | part of a string | [[String functions]] |
| `systype()` | the kind of system (unix) | [[System functions]] |
| `tan()` | tangent of an angle in radians | [[Math functions]] |
| `term_height()` | terminal height (wpmu) | [[Screen and status functions]] |
| `term_width()` | terminal width (wpmu) | [[Screen and status functions]] |
| `test()` | evaluate text as an expression | [[Matching and evaluation functions]] |
| `tfclose()` | close a stream | [[File and stream functions]] |
| `tfflush()` | flush a stream | [[File and stream functions]] |
| `tfopen()` | open a stream | [[File and stream functions]] |
| `tfread()` | read a line from a stream | [[File and stream functions]] |
| `tfreadable()` | whether a read would answer at once | [[File and stream functions]] |
| `tfwrite()` | write a line to a stream | [[File and stream functions]] |
| `time()` | the current time | [[Time functions]] |
| `tolower()` | to small letters | [[String functions]] |
| `toupper()` | to capital letters | [[String functions]] |
| `trunc()` | drop the fraction | [[Math functions]] |
| `whatis()` | the type of a value | [[Matching and evaluation functions]] |
| `winlines()` | the height of the output window | [[Screen and status functions]] |
| `world_info()` | a setting of a world | [[World and connection functions]] |
| `worldfile()` | the world definitions file (wpmu) | [[World and connection functions]] |

## See also

[[The scripting language]], [[Expressions]], [[Substitution]], [[Special variables]], [[Command reference]]
