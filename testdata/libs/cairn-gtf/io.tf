;;; io: output, small commands, echo controls and send helpers (spec 11-io).
;;; /echo, /send, /prompt, /substitute, /sys and /sh are engine built-ins.
;;; /paste and /cat read typed lines with tfread(), so they work only when typed.
;;; /load -s

/load -o -q base.tf

/if (time_format =~ "") /set time_format=%H:%M%; /endif

/def -i _echo = /(echo({*}))

/def -i time = \
  /(echo(ftime({#} ? {*} : time_format)))%; \
  /return time()

/def -i rand = \
  /if ({#} > 2) \
    /echo -e %% rand: too many arguments%; \
  /else \
    /(echo({#} == 0 ? rand() : {#} == 1 ? rand({1}) : rand({1}, {2})))%; \
  /endif

/def -i runtime = \
  /let _real=$[time()]%; \
  /let _cpu=$[cputime()]%; \
  /eval -s0 %{*}%; \
  /let _status=%?%; \
  /echo - real=$[time() - _real] cpu=$[cputime() - _cpu]%; \
  /return _status

;; vercmp("maj.min level rev", ...): the raw difference of the first part that
;; differs. The first letters order alpha < beta < gamma < stable. A dotted
;; version, as /ver gives, is read too: "maj.min[.patch][-level[.rev]]", stable
;; when no level is named.
/def -i gtf__version = \
  /if (regmatch("^([0-9]+)\\.([0-9]+) (alpha|beta|gamma|stable) ([0-9]*)$", {1})) \
    /return list_new({P1} + 0, {P2} + 0, 0, ascii({P3}), {P4} + 0)%; \
  /endif%; \
  /if (regmatch("^([0-9]+)\\.([0-9]+)(?:\\.([0-9]+))?(?:-(alpha|beta|gamma|stable)(?:\\.([0-9]+))?)?$", {1})) \
    /return list_new({P1} + 0, {P2} + 0, {P3} + 0, ascii({P4} !~ "" ? {P4} : "stable"), {P5} + 0)%; \
  /endif%; \
  /echo -e %% vercmp: Bad version format "%{1}"%; \
  /return ""

/def -i vercmp = \
  /let _a=%; \
  /let _b=%; \
  /(_a := gtf__version({1}))%; \
  /if (_a =~ "") /return -2%; /endif%; \
  /(_b := gtf__version({2}))%; \
  /if (_b =~ "") /return -2%; /endif%; \
  /foreach _part in list_new(0, 1, 2, 3, 4)%; \
    /let _diff=$[list_get(_a, _part) - list_get(_b, _part)]%; \
    /if (_diff != 0) /return _diff%; /endif%; \
  /done%; \
  /return 0

/def -i cd = \
  /@lcd %{*-%{HOME}}%; \
  /@lcd
/def -i pwd = \
  /let _shown=$(/@lcd)%; \
  /if (regmatch("^% Current directory is (.*)$", _shown)) /result {P1}%; /endif

/def -i man = /@help %*
/def -i bg = /@fg -n

/def -i grab = \
  /dokey DLINE%; \
  /(input({*}))

;;; Echo controls: /~do_prefix <k|m|q> [on|off|0|1|prefix].
/def -i ~do_prefix = \
  /let _kind=%1%; \
  /let _arg=%-1%; \
  /let _values=%; \
  /(_values := set_from(words(_kind =~ "m" ? "off on 0 1 all 2" : "off on 0 1")))%; \
  /if (_arg =~ "") \
    /set %{_kind}echo%; \
  /elseif (set_has(_values, tolower(_arg))) \
    /set %{_kind}echo=%{_arg}%; \
  /else \
    /set %{_kind}prefix=%{_arg}%; \
    /set %{_kind}prefix%; \
    /set %{_kind}echo=on%; \
  /endif%; \
  /return 1

/def -i kecho = /~do_prefix k %*
/def -i mecho = /~do_prefix m %*
/def -i qecho = /~do_prefix q %*

;;; Send helpers
;; /~send <world> sends the caller's _text there, as its opt_h and opt_n say.
/def -i ~send = \
  /let _flags=%; \
  /if (opt_h) /(_flags := "-h ")%; /endif%; \
  /if (opt_n) /(_flags := strcat(_flags, "-n "))%; /endif%; \
  /@send %{_flags} -w%{1} - %{_text}

/def -i paste = \
  /if (!getopts("w:nsptxqhe:a:", "")) /return 0%; /endif%; \
  /if (opt_p & opt_t) /echo -e %% paste: Options -p and -t are mutually exclusive.%; /return 0%; /endif%; \
  /if (opt_x & opt_w !~ "") /echo -e %% paste: Options -x and -w are mutually exclusive.%; /return 0%; /endif%; \
  /let _end=/endpaste%; \
  /let _abort=/abort%; \
  /if (opt_e !~ "") /(_end := opt_e)%; /endif%; \
  /if (opt_a !~ "") /(_abort := opt_a)%; /endif%; \
  /let _pre=%; \
  /if (!opt_n) \
    /(_pre := strcat({#} ? {*} : paste_prefix !~ "" ? paste_prefix : ":|", " "))%; \
  /endif%; \
  /let _world=%; \
  /(_world := (opt_w !~ "") ? opt_w : ${world_name})%; \
  /if (!opt_q) \
    /(echo(strcat('%% Entering paste mode.  Type "', _end, '" or "." to end, or "', _abort, '" to abort.'), "B"))%; \
  /endif%; \
  /let _line=%; \
  /let _held=%; \
  /let _have=0%; \
  /while (1) \
    /if (tfread("i", _line) < 0) /return 0%; /endif%; \
    /if (tolower(_line) =~ tolower(_abort)) /return 0%; /endif%; \
    /if (tolower(_line) =~ tolower(_end) | _line =~ ".") /break%; /endif%; \
    /if (_line =~ "/quit" | substr(_line, 0, 5) =~ "/help") \
      /(echo(strcat('%% Type "', _end, '" or "@{B}.@{n}" to end /paste, or ', _abort, ' to abort.'), "", "i", 1))%; \
    /endif%; \
    /if (!opt_s) \
      /if (regmatch(" +$$", _line)) /(_line := {PL})%; /endif%; \
    /endif%; \
    /if (opt_p | opt_t) \
      /let _lead=$[regmatch("^ *", _line) ? strlen({P0}) : 0]%; \
    /endif%; \
    /if (opt_p) \
      /if (_lead < strlen(_line)) \
        /(_held := _have ? strcat(_held, " ", substr(_line, _lead)) : substr(_line, _lead), \
          _have := 1)%; \
      /elseif (_have) \
        /~paste_line%; \
        /(_held := "")%; \
        /~paste_line%; \
        /(_have := 0)%; \
      /endif%; \
    /elseif (opt_t) \
      /if (_have & _lead >= strlen(_held)) \
        /(_held := strcat(_held, substr(_line, strlen(_held))))%; \
      /else \
        /if (_have) /~paste_line%; /endif%; \
        /(_held := _line, _have := 1)%; \
      /endif%; \
    /else \
      /(_held := _line)%; \
      /~paste_line%; \
    /endif%; \
  /done%; \
  /if (_have) /~paste_line%; /endif%; \
  /return 1

;; _held as one pasted line.
/def -i ~paste_line = \
  /let _whole=$[strcat(_pre, _held)]%; \
  /if (opt_x & substr(_whole, 0, 1) =~ "/") \
    /eval -s0 %{_whole}%; \
  /else \
    /(send(_whole, _world, (opt_h | opt_x) ? "h" : ""))%; \
  /endif

/def -i cat = \
  /let _each=0%; \
  /if ({#}) /(_each := 1)%; /endif%; \
  /(echo('%% Entering cat mode.  Type "." to end.'))%; \
  /let _line=%; \
  /let _all=%; \
  /let _parts=%; \
  /(_parts := list_new())%; \
  /while (tfread("i", _line) >= 0) \
    /if (_line =~ ".") /break%; /endif%; \
    /if (_line =~ "/quit") /(echo('%% Type "." to end /cat.'))%; /endif%; \
    /if (_each) /(list_push(_parts, _line))%; \
    /else /(_all := strcat(_all, _line))%; \
    /endif%; \
  /done%; \
  /if (!_each) /(list_push(_parts, _all))%; /endif%; \
  /foreach _part in _parts%; \
    /recordline -i - %{_part}%; \
    /eval -s0 %{_part}%; \
  /done

;; The input history, one line each.
/def -i ~input_history_list = /@recall -i %{*-0-}

;; A command in the user's own shell.
/def -i psh = /@sys exec "$${SHELL:-/bin/sh}" -c $[shell_quote({*})]

;;; Markers around a command's output (spec 41, TOL-1x). Scripts set triggers
;;; on %outputprefix and %outputsuffix before calling.
;; One marker: <tag:serial:random>.
/def -i gtf__marker = /return strcat("<", {1}, ":", _pfx_counter, ":", rand(1000000), ">")

/def -i pfxgen = \
  /set _pfx_counter=$[_pfx_counter + 1]%; \
  /set outputprefix=$[gtf__marker("pre")]%; \
  /set outputsuffix=$[gtf__marker("suf")]

/pfxgen

;; A world argument is written name or -wname; none is the current world.
/def -i gtf__world_name = /result substr({1}, 0, 2) =~ "-w" ? substr({1}, 2) : {1}

/def -i pfxon = \
  /let _world=%; \
  /(_world := gtf__world_name({1}), \
    send(strcat("OUTPUTPREFIX ", outputprefix), _world), \
    send(strcat("OUTPUTSUFFIX ", outputsuffix), _world))

/def -i pfxoff = \
  /let _world=%; \
  /(_world := gtf__world_name({1}), \
    send("OUTPUTPREFIX", _world), \
    send("OUTPUTSUFFIX", _world))

/def -i pfcmd = \
  /let _command=%; \
  /let _world=%; \
  /(_command := {1}, _world := {2})%; \
  /pfxon %{_world}%; \
  /let _sent=$[send(_command, _world)]%; \
  /pfxoff %{_world}%; \
  /pfxgen%; \
  /return !!_sent

/def -i pcmd = \
  /if (!getopts("w:", "")) /return 0%; /endif%; \
  /(pfcmd({*}, opt_w))

;;; /lua, /js, lua() and js() over the engine's interop. The host registers each
;;; language; the call needs script.lua or script.js. As a command the value is
;;; printed, as a function returned; /lua -v<var> <code> leaves it in <var>.
;;; A command of the same name from the application takes their place.
/def -i lua = \
  /if ({1} =/ "-v?*") /@interop %1 lua %-1%; \
  /else /result interop("lua", {*})%; \
  /endif
/def -i js = \
  /if ({1} =/ "-v?*") /@interop %1 js %-1%; \
  /else /result interop("js", {*})%; \
  /endif
;; An application's own /lua or /js wins over these.
/~yield_to_host lua js
