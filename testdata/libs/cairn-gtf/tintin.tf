;;; tintin: command names from other clients, over the gtflib commands, and
;;; a basic set of TinTin's # commands (spec 45, TIN). Type #help.
;;; Not loaded by default: /require tintin.tf
;;; /load -s

/load -o -q base.tf
/load -o -q io.tf
/load -o -q defs.tf
/load -o -q alias.tf
/load -o -q map.tf
/load -o -q spedwalk.tf
/load -o -q tick.tf

;; Names that are another command with the same arguments.
/def -i ~gtf_synonyms = \
  /foreach _name,_command in map_new("action","/trig", "unaction","/untrig", "all","/@send -W", "bell","/@beep", \
      "end","/@quit", "read","/@load", "showme","/_echo", "system","/@sh", "variable","/@set", \
      "unvariable","/@unset", "unhighlight","/nohilite", "ungag","/nogag", "zap","/@dc")%; \
    /def -i %{_name} = %{_command} %%*%; \
  /done%; \
  /foreach _name,_text in map_new("boss","boss: Not implemented.", "char","char: Not implemented.", \
      "message","message: Not implemented; use hooks with gags.", "presub","presub: Use the -F flag in triggers that call /substitute.")%; \
    /def -i %{_name} = /echo -e %{_text}%; \
  /done
/~gtf_synonyms
/undef ~gtf_synonyms

/def -i antisubstitute = \
  /let _pattern=$(/escape ' %*)%; \
  /def -p9999 -mglob -t'%{_pattern}'
/def -i highlight = \
  /let _pattern=$(/escape ' %*)%; \
  /if ({#}) /def -ah -mglob -t'%{_pattern}'%; \
  /else /set hilite=on%; /echo -e %% Hilites enabled.%; \
  /endif
/def -i history = /@recall -i %{*-0-}
/def -i ignore = /toggle borg%; /set borg
/def -i math = /@test %1 := %-1
/def -i nop = /:
/def -i write = \
  /if (!{#}) /echo -e %% usage: /write <filename>%; /return 0%; /endif%; \
  /@save %*
/def -i session = \
  /if (!{#}) /@listworlds%; \
  /else /@addworld %1 %2 %3%; /@connect %1%; \
  /endif
;; /split is a library command in the base; here it is the screen.
/@purge -i -msimple split
/def -i split = /@set visual=on
/def -i unsplit = /@set visual=off
/def -i verbatim = \
  /if ({#}) /@set sub=%*%; \
  /else /set sub=$[sub =~ "on" ? "off" : "on"]%; \
  /endif
/def -i wizlist = /@help authors

;; /snoop [world]: show that world's lines, named, wherever you are; again to stop.
/def -i snoop = \
  /ismacro -msimple _snoop_%{1}%; \
  /if ({?}) \
    /@purge -i -msimple _snoop_%{1}%; \
    /@purge -i -msimple _snoopbg_%{1}%; \
    /echo -e %% Snooping %{1} disabled.%; \
    /return 1%; \
  /endif%; \
  /def -i -ag -pmaxpri -F -q -w'%{1}' -t'*' _snoop_%{1} = /echo - $${world_name}: %%*%; \
  /def -i -ag -q -w'%{1}' -h'BGTRIG' _snoopbg_%{1}%; \
  /set background=on%; \
  /set bg_output=on%; \
  /set borg=on%; \
  /echo -e %% Snooping %{1} enabled.
;;; The # commands (spec 45).
;; Entries are kept in maps, pattern or name to text. Text from the game is
;; put into a command with its special characters replaced, so that it is
;; never read as a separator, a brace, a variable or a command.
/if (!tt_loaded) \
  /test tt_alias := map_new()%; \
  /test tt_var := map_new()%; \
  /test tt_action := map_new()%; \
  /test tt_pri := map_new()%; \
  /test tt_gag := map_new()%; \
  /test tt_sub := map_new()%; \
  /test tt_hl := map_new()%; \
  /test tt_ticker := map_new()%; \
  /test tt_secs := map_new()%; \
  /test tt_tickpid := map_new()%; \
  /test tt_wait := map_new()%; \
  /test tt_ids := map_new()%; \
  /set tt_seq=0%; \
  /set tt_busy=0%; \
  /set tt_loaded=1%; \
  /endif

/def -i tt_commands = /result "action alias delay gag help highlight nop read showme substitute \
  ticker unaction unalias ungag unhighlight unsubstitute unticker unvariable variable"

;; tt_name(word): the command a word after # names or abbreviates, "" if none.
/def -i tt_name = \
  /if (regmatch("^[0-9]+$$", {1})) /result "repeat"%; /endif%; \
  /if ({1} =~ "") /result ""%; /endif%; \
  /let _all=$[tt_commands()]%; \
  /let _word=$[tolower({1})]%; \
  /while (regmatch("^ *([a-z]+)(.*)$$", _all)) \
    /let _name=%{P1}%; \
    /test _all := {P2}%; \
    /if (strstr(_name, _word) == 0) /result _name%; /endif%; \
  /done%; \
  /result ""

;;; Text.
/def -i tt_special = /result strcat(";{}", char(36), char(37), char(35), char(92))

/def -i tt_enc = \
  /let _s=%; /test _s := {1}%; \
  /let _sp=$[tt_special()]%; \
  /let _i=0%; \
  /while (_i < 7) \
    /test _s := replace(substr(_sp, _i, 1), char(57344 + _i), _s)%; \
    /test ++_i%; \
  /done%; \
  /result _s

/def -i tt_dec = \
  /let _s=%; /test _s := {1}%; \
  /let _sp=$[tt_special()]%; \
  /let _i=0%; \
  /while (_i < 7) \
    /test _s := replace(char(57344 + _i), substr(_sp, _i, 1), _s)%; \
    /test ++_i%; \
  /done%; \
  /result _s

/def -i tt_trim = \
  /if (regmatch("^ *(.*[^ ]) *$$", {1})) /result {P1}%; /endif%; \
  /result ""

;; tt_close(text): where the brace that opens text is closed, or -1.
/def -i tt_close = \
  /let _i=0%; \
  /let _d=0%; \
  /while (_i < strlen({1})) \
    /if (substr({1}, _i, 1) =~ "{") /test ++_d%; \
    /elseif (substr({1}, _i, 1) =~ "}") \
      /test --_d%; \
      /if (_d == 0) /result _i%; /endif%; \
    /endif%; \
    /test ++_i%; \
  /done%; \
  /result -1

;; tt_split(text): the commands of a line, at the ; outside braces. "\;" is a ;.
/def -i tt_split = \
  /let _list=%; /test _list := list_new()%; \
  /let _cur=%; \
  /let _c=%; \
  /let _i=0%; \
  /let _d=0%; \
  /while (_i < strlen({1})) \
    /test _c := substr({1}, _i, 1)%; \
    /if (_c =~ char(92) & substr({1}, _i + 1, 1) =~ ";") \
      /test _c := tt_enc(";"), ++_i%; \
    /elseif (_c =~ "{") /test ++_d%; \
    /elseif (_c =~ "}") /test --_d%; \
    /endif%; \
    /if (_c =~ ";" & _d <= 0) \
      /test list_push(_list, _cur)%; \
      /test _cur := ""%; \
    /else \
      /test _cur := strcat(_cur, _c)%; \
    /endif%; \
    /test ++_i%; \
  /done%; \
  /test list_push(_list, _cur)%; \
  /result _list

;; The next argument of tt_r: {braced}, or a word.
/def -i tt_next = \
  /let _s=%; /test _s := tt_trim(tt_r)%; \
  /let _end=0%; \
  /if (substr(_s, 0, 1) =~ "{") \
    /test _end := tt_close(_s)%; \
    /if (_end < 0) /test _end := strlen(_s)%; /endif%; \
    /test tt_r := substr(_s, _end + 1)%; \
    /result substr(_s, 1, _end - 1)%; \
  /endif%; \
  /test _end := strchr(_s, " ")%; \
  /if (_end < 0) /test _end := strlen(_s)%; /endif%; \
  /test tt_r := substr(_s, _end)%; \
  /result substr(_s, 0, _end)

;; An argument that takes the rest of the line when it has no braces.
/def -i tt_rest = \
  /let _s=%; /test _s := tt_trim(tt_r)%; \
  /if (substr(_s, 0, 1) =~ "{") /result tt_next()%; /endif%; \
  /set tt_r=%; \
  /result _s

;; Puts the variables into text: $name and ${name}; unknown names stay.
/def -i tt_vars = \
  /let _in=%; /test _in := {1}%; \
  /let _out=%; \
  /let _at=0%; \
  /while ((_at := strchr(_in, char(36))) >= 0) \
    /test _out := strcat(_out, substr(_in, 0, _at))%; \
    /test _in := substr(_in, _at + 1)%; \
    /if (regmatch("^(?:([A-Za-z_][A-Za-z0-9_]*)|[{]([A-Za-z_][A-Za-z0-9_]*)[}])", _in) & \
         map_has(tt_var, strcat({P1}, {P2}))) \
      /test _out := strcat(_out, map_get(tt_var, strcat({P1}, {P2})))%; \
      /test _in := {PR}%; \
    /else \
      /test _out := strcat(_out, char(36))%; \
    /endif%; \
  /done%; \
  /result strcat(_out, _in)

;; tt_fill(body, captures): %0..%99 become the captures; %%1 becomes %1.
/def -i tt_fill = \
  /let _in=%; /test _in := {1}%; \
  /let _out=%; \
  /let _at=0%; \
  /let _pc=$[char(37)]%; \
  /while ((_at := strchr(_in, _pc)) >= 0) \
    /test _out := strcat(_out, substr(_in, 0, _at))%; \
    /test _in := substr(_in, _at + 1)%; \
    /if (regmatch("^[0-9][0-9]?", _in)) \
      /test _out := strcat(_out, map_get({2}, {P0}))%; \
      /test _in := {PR}%; \
    /elseif (regmatch(strcat("^", _pc, "([0-9][0-9]?)"), _in)) \
      /test _out := strcat(_out, _pc, {P1})%; \
      /test _in := {PR}%; \
    /else \
      /test _out := strcat(_out, _pc)%; \
    /endif%; \
  /done%; \
  /result strcat(_out, _in)

;;; Running.
;; Sends a line past these hooks; other SEND hooks still see it.
/def -i ~tt_send = \
  /let _was=%{tt_busy}%; \
  /set tt_busy=1%; \
  /@send -h - %{*}%; \
  /set tt_busy=%{_was}

;; tt_exec(text, aliases in use, depth)
/def -i tt_exec = \
  /if ({3} > 10) /echo -e %% #alias: too many levels%; /return 0%; /endif%; \
  /let _list=%; /test _list := tt_split({1})%; \
  /let _n=$[list_len(_list)]%; \
  /let _i=0%; \
  /let _seg=%; \
  /let _cmd=%; \
  /let _word=%; \
  /let _after=%; \
  /let _first=%; \
  /let _tail=%; \
  /while (_i < _n) \
    /test _seg := list_get(_list, _i)%; \
    /test _cmd := tt_trim(_seg)%; \
    /test _word := "", _first := ""%; \
    /if (regmatch("^#([A-Za-z0-9]+)(.*)$$", _cmd)) /test _word := {P1}, _after := {P2}%; /endif%; \
    /if (regmatch("^([^ ]+) *(.*)$$", _cmd)) /test _first := {P1}, _tail := {P2}%; /endif%; \
    /if (_word !~ "" & tt_name(_word) !~ "" & !regmatch("^#[0-9]+$$", _cmd)) \
      /test tt_do(_word, _after, {2}, {3})%; \
    /elseif (_first !~ "" & map_has(tt_alias, _first) & strstr({2}, strcat(" ", _first, " ")) < 0) \
      /test tt_expand(_first, _tail, {2}, {3})%; \
    /elseif (_cmd !~ "" | _n == 1) \
      /~tt_send $[tt_dec(tt_vars(_seg))]%; \
    /endif%; \
    /test ++_i%; \
  /done

;; tt_expand(alias, arguments, aliases in use, depth)
/def -i tt_expand = \
  /let _body=%; /test _body := map_get(tt_alias, {1})%; \
  /let _args=%; /test _args := tt_vars({2})%; \
  /if (regmatch(strcat(char(37), "[0-9]"), _body)) \
    /let _caps=%; /test _caps := map_new("0", tt_enc(_args))%; \
    /let _n=1%; \
    /set tt_r=%; /test tt_r := _args%; \
    /while (_n <= 9) \
      /test map_set(_caps, strcat(_n), tt_enc(tt_next()))%; \
      /test ++_n%; \
    /done%; \
    /test _body := tt_fill(_body, _caps)%; \
  /elseif (_args !~ "") \
    /test _body := strcat(_body, " ", tt_enc(_args))%; \
  /endif%; \
  /test tt_exec(_body, strcat({3}, " ", {1}, " "), {4} + 1)

;; A line a SEND hook caught. Only what was just typed is read; a line a script
;; or a trigger sends goes on unchanged.
/def -i ~tt_input = \
  /let _line=%; /test _line := {*}%; \
  /let _last=%; /test _last := $$(/recall -i 1)%; \
  /if (replace(" ", "", _line) !~ replace(" ", "", _last) | substr(_line, 0, 1) =~ ";" | \
       regmatch("^#[0-9]+ *$$", _line) | (substr(_line, 0, 1) =~ char(35) & \
        !(regmatch("^.([A-Za-z0-9]+)( |$$)", _line) & tt_name({P1}) !~ ""))) \
    /~tt_send %{*}%; \
    /return%; \
  /endif%; \
  /test tt_exec(_line, "", 0)

/def -i -p100 -E(!tt_busy) -mregexp -h'SEND ^#|;|[$$]' ~tt_hook = /~tt_input %*

;;; The commands.
;; tt_do(word, arguments, aliases in use, depth)
/def -i tt_do = \
  /let _name=$[tt_name({1})]%; \
  /set tt_r=%; /test tt_r := {2}%; \
  /if (_name =~ "repeat") \
    /let _count=$[{1} > 100 ? 100 : {1} + 0]%; \
    /let _body=%; /test _body := tt_rest()%; \
    /let _i=0%; \
    /while (_i < _count) \
      /test tt_exec(_body, {3}, {4} + 1)%; \
      /test ++_i%; \
    /done%; \
  /else \
    /~tt_cmd_%{_name}%; \
  /endif

/def -i ~tt_cmd_nop = /return
/def -i ~tt_cmd_showme = /@echo - $[tt_dec(tt_vars(tt_rest()))]

/def -i ~tt_cmd_help = \
  /echo - TinTin commands here (may be shortened: #act, #al, #sub):%; \
  /echo - #alias {name} {commands}            #unalias {name}%; \
  /echo - #action {pattern} {commands} {pri}  #unaction {pattern}%; \
  /echo - #substitute {pattern} {new text}    #unsubstitute {pattern}%; \
  /echo - #gag {pattern}                      #ungag {pattern}%; \
  /echo - #highlight {pattern} {colour}       #unhighlight {pattern}%; \
  /echo - #variable {name} {value}            #unvariable {name}%; \
  /echo - #ticker {name} {commands} {seconds} #unticker {name}%; \
  /echo - #delay {seconds} {commands}         #showme {text}%; \
  /echo - #3 {commands} repeats               #read {file}, #nop, #help%; \
  /echo - Separate commands with ; and use %%0-%%9 and $$name. With no argument a command lists.

;; tt_list(command, map, name or pattern)
/def -i tt_list = \
  /let _keys=%; /test _keys := map_keys({2})%; \
  /let _i=0%; \
  /let _found=0%; \
  /let _k=%; \
  /let _v=%; \
  /while (_i < list_len(_keys)) \
    /test _k := list_get(_keys, _i)%; \
    /if ({3} =~ "" | _k =~ {3} | _k =/ {3}) \
      /test _v := map_get({2}, _k)%; \
      /if ({1} =~ "gag") /echo - #gag {%{_k}}%; \
      /elseif ({1} =~ "ticker") /echo - #ticker {%{_k}} {$[tt_dec(_v)]} {$[map_get(tt_secs, _k)]}%; \
      /else /echo - #%{1} {%{_k}} {$[tt_dec(_v)]}%; \
      /endif%; \
      /test ++_found%; \
    /endif%; \
    /test ++_i%; \
  /done%; \
  /if (!_found) /echo -e %% #%{1}: nothing $[{3} =~ "" ? "defined" : "matches"]%; /endif

/def -i ~tt_cmd_alias = \
  /let _k=%; /test _k := tt_next()%; \
  /if (tt_trim(tt_r) =~ "") /test tt_list("alias", tt_alias, _k)%; /return%; /endif%; \
  /test map_set(tt_alias, _k, tt_rest())%; \
  /let _glob=$[escape("'", gtf__literal(_k))]%; \
  /if (!map_has(tt_ids, strcat("alias ", _k))) \
    /test map_set(tt_ids, strcat("alias ", _k), ++tt_seq)%; \
  /endif%; \
  /let _id=$[map_get(tt_ids, strcat("alias ", _k))]%; \
  /def -i -p100 -E(!tt_busy) -h'SEND {%{_glob}}*' ~tt_alias_%{_id} = /~tt_input %%*

/def -i ~tt_cmd_variable = \
  /let _k=%; /test _k := tt_next()%; \
  /if (tt_trim(tt_r) =~ "") /test tt_list("variable", tt_var, _k)%; /return%; /endif%; \
  /test map_set(tt_var, _k, tt_vars(tt_rest()))

;;; Triggers.
;; tt_re(pattern): TinTin's pattern as a regular expression. tt_nums is set to
;; the capture number of each group.
/def -i tt_re = \
  /let _re=(?-i)%; \
  /let _in=%; /test _in := {1}%; \
  /let _c=%; \
  /let _next=1%; \
  /let _wild=0%; \
  /let _first=1%; \
  /set tt_nums=%; \
  /if (substr(_in, 0, 1) =~ "^") /test _re := strcat(_re, "^"), _in := substr(_in, 1)%; /endif%; \
  /while (_in !~ "") \
    /test _wild := 0%; \
    /if (regmatch(strcat("^", char(37), "([0-9][0-9]?)"), _in)) \
      /test _wild := {P1} + 0, _in := {PR}%; \
    /elseif (regmatch(strcat("^(", char(37), "?[*])"), _in)) \
      /test _wild := _next, _in := {PR}%; \
    /else \
      /if (substr(_in, 0, 2) =~ strcat(char(37), char(37))) /test _in := substr(_in, 1)%; /endif%; \
      /test _c := substr(_in, 0, 1), _in := substr(_in, 1)%; \
      /if (_c =~ char(36) & _in =~ "") /test _re := strcat(_re, _c)%; \
      /else \
        /if (strchr(strcat(".^*+?()[]{}|", char(36), char(92)), _c) >= 0) \
          /test _c := strcat(char(92), _c)%; \
        /endif%; \
        /test _re := strcat(_re, _c)%; \
      /endif%; \
    /endif%; \
    /if (_wild) \
      /test tt_nums := strcat(tt_nums, " ", _wild), _next := _wild + 1%; \
      /test _re := strcat(_re, _in =~ "" ? "(.*)" : "(.*?)")%; \
    /endif%; \
  /done%; \
  /result _re

;; Makes the trigger of one entry: tt_trigger(kind, pattern, options)
/def -i tt_trigger = \
  /let _key=$[strcat({1}, " ", {2})]%; \
  /if (!map_has(tt_ids, _key)) /test map_set(tt_ids, _key, ++tt_seq)%; /endif%; \
  /let _id=$[map_get(tt_ids, _key)]%; \
  /let _re=%; /test _re := escape("'", tt_re({2}))%; \
  /let _opts=%; /test _opts := {3}%; \
  /@purge -i -msimple ~tt_trig_%{_id}%; \
  /let _k=$[tt_word({2})]%; \
  /def -i %{_opts} -mregexp -t'%{_re}' ~tt_trig_%{_id} = /~tt_fire_%{1} %{_k} %%*

;; The captures of line against pattern, ready for tt_fill.
/def -i tt_captures = \
  /if (!regmatch(tt_re({1}), {2})) /result map_new()%; /endif%; \
  /let _caps=%; /test _caps := map_new("0", tt_enc({P0}))%; \
  /let _g=%; /test _g := list_new({P1}, {P2}, {P3}, {P4}, {P5}, {P6}, {P7}, {P8}, {P9})%; \
  /let _nums=%{tt_nums}%; \
  /let _i=0%; \
  /while (_i < 9 & regmatch("^ *([0-9]+)(.*)$$", _nums)) \
    /test _nums := {P2}%; \
    /test map_set(_caps, {P1}, tt_enc(list_get(_g, _i)))%; \
    /test ++_i%; \
  /done%; \
  /result _caps

;; The key of an entry comes encoded as one word; the line follows it.
/def -i tt_key = \
  /result tt_dec(replace(char(57351), " ", {1}))

/def -i ~tt_fire_action = \
  /let _k=$[tt_key({1})]%; \
  /let _line=%; /test _line := {-1}%; \
  /test tt_exec(tt_fill(map_get(tt_action, _k), tt_captures(_k, _line)), "", 0)

/def -i ~tt_fire_sub = \
  /let _k=$[tt_key({1})]%; \
  /let _in=%; /test _in := {-1}%; \
  /let _out=%; \
  /let _hit=%; \
  /let _after=%; \
  /let _before=%; \
  /let _re=$[tt_re(_k)]%; \
  /while (_in !~ "" & regmatch(_re, _in) & {P0} !~ "") \
    /test _before := {PL}, _hit := {P0}, _after := {PR}%; \
    /test _out := strcat(_out, _before, \
      tt_dec(tt_vars(tt_fill(map_get(tt_sub, _k), tt_captures(_k, _hit)))))%; \
    /test _in := _after%; \
    /if (substr(_k, 0, 1) =~ "^") /break%; /endif%; \
  /done%; \
  /substitute -- $[strcat(_out, _in)]

;; A pattern as one word, for a trigger's body.
/def -i tt_word = /result replace(" ", char(57351), tt_enc({1}))

/def -i ~tt_cmd_action = \
  /let _k=%; /test _k := tt_next()%; \
  /if (tt_trim(tt_r) =~ "") /test tt_list("action", tt_action, _k)%; /return%; /endif%; \
  /test map_set(tt_action, _k, tt_rest())%; \
  /let _pri=%; /test _pri := tt_next()%; \
  /if (!regmatch("^[0-9]([.][0-9]+)?$$", _pri)) /test _pri := "5"%; /endif%; \
  /test map_set(tt_pri, _k, _pri)%; \
  /test tt_trigger("action", _k, strcat("-p", 1000 - trunc(_pri * 10)))

/def -i ~tt_cmd_substitute = \
  /let _k=%; /test _k := tt_next()%; \
  /if (tt_trim(tt_r) =~ "") /test tt_list("substitute", tt_sub, _k)%; /return%; /endif%; \
  /test map_set(tt_sub, _k, tt_rest())%; \
  /test tt_trigger("sub", _k, "-F -p2000")

/def -i ~tt_cmd_gag = \
  /let _k=%; /test _k := tt_rest()%; \
  /if (_k =~ "") /test tt_list("gag", tt_gag, "")%; /return%; /endif%; \
  /test map_set(tt_gag, _k, "")%; \
  /test tt_trigger("gag", _k, "-F -p2001 -ag")

/def -i ~tt_fire_gag = /return
/def -i ~tt_fire_hl = /return

;; TinTin's colour names as tf attributes; "" if one is unknown.
/def -i tt_colour = \
  /let _in=$[tolower({1})]%; \
  /let _out=%; \
  /let _w=%; \
  /let _a=%; \
  /let _bg=0%; \
  /let _bold=0%; \
  /while (regmatch("^[ ,;]*([^ ,;]+)(.*)$$", _in)) \
    /test _w := {P1}, _in := {P2}, _a := ""%; \
    /if (_w =~ "light" | _w =~ "bold") /test _bold := 1%; \
    /elseif (_w =~ "b") /test _bg := 1%; \
    /elseif (_w =~ "underscore" | _w =~ "underline") /test _a := "u"%; \
    /elseif (_w =~ "reverse") /test _a := "r"%; \
    /elseif (_w =~ "blink") /test _a := "f"%; \
    /elseif (_w =~ "dim") /test _a := "d"%; \
    /else \
      /if (regmatch("^(black|red|green|yellow|blue|magenta|cyan|white)$$", _w)) /test _a := _w%; \
      /elseif (_w =~ "orange") /test _a := "rgb530"%; \
      /elseif (_w =~ "pink") /test _a := "rgb533"%; \
      /elseif (_w =~ "azure") /test _a := "rgb035"%; \
      /elseif (_w =~ "jade") /test _a := "rgb052"%; \
      /elseif (_w =~ "violet") /test _a := "rgb305"%; \
      /elseif (regmatch("^<([a-f])([a-f])([a-f])>$$", _w)) \
        /test _a := strcat("rgb", strstr("abcdef", {P1}), strstr("abcdef", {P2}), strstr("abcdef", {P3}))%; \
      /else /result ""%; \
      /endif%; \
      /test _a := strcat(_bg ? "Cbg" : "C", _a), _bg := 0%; \
    /endif%; \
    /if (_a !~ "") /test _out := strcat(_out, _out =~ "" ? "" : ",", _a)%; /endif%; \
  /done%; \
  /if (_bold) /test _out := strcat("B", _out =~ "" ? "" : ",", _out)%; /endif%; \
  /result _out

/def -i ~tt_cmd_highlight = \
  /let _k=%; /test _k := tt_next()%; \
  /if (tt_trim(tt_r) =~ "") /test tt_list("highlight", tt_hl, _k)%; /return%; /endif%; \
  /let _colour=%; /test _colour := tt_rest()%; \
  /let _attr=$[tt_colour(_colour)]%; \
  /if (_attr =~ "") /echo -e %% #highlight: unknown colour: %{_colour}%; /return%; /endif%; \
  /test map_set(tt_hl, _k, _colour)%; \
  /test tt_trigger("hl", _k, strcat("-F -p2000 -P0", _attr))

;;; Timers.
/def -i ~tt_cmd_delay = \
  /let _secs=%; /test _secs := tt_vars(tt_next())%; \
  /let _body=%; /test _body := tt_rest()%; \
  /if (!regmatch("^[0-9]*[.]?[0-9]+$$", _secs) | _body =~ "") \
    /echo -e %% #delay {seconds} {commands}%; /return%; \
  /endif%; \
  /test map_set(tt_wait, strcat(++tt_seq), _body)%; \
  /repeat -%{_secs} 1 /~tt_due %{tt_seq}

/def -i ~tt_due = \
  /let _body=%; /test _body := map_get(tt_wait, {1})%; \
  /test map_del(tt_wait, {1})%; \
  /test tt_exec(_body, "", 0)

/def -i tt_stop = \
  /if (map_has(tt_tickpid, {1})) \
    /kill $[map_get(tt_tickpid, {1})]%; \
    /test map_del(tt_tickpid, {1})%; \
  /endif

/def -i ~tt_cmd_ticker = \
  /let _k=%; /test _k := tt_next()%; \
  /if (tt_trim(tt_r) =~ "") /test tt_list("ticker", tt_ticker, _k)%; /return%; /endif%; \
  /let _body=%; /test _body := tt_next()%; \
  /let _secs=%; /test _secs := tt_vars(tt_next())%; \
  /if (!regmatch("^[0-9]*[.]?[0-9]+$$", _secs) | _secs <= 0) \
    /echo -e %% #ticker {name} {commands} {seconds}%; /return%; \
  /endif%; \
  /test tt_stop(_k)%; \
  /test map_set(tt_ticker, _k, _body)%; \
  /test map_set(tt_secs, _k, _secs)%; \
  /repeat -%{_secs} i /~tt_tick $[tt_word(_k)]%; \
  /test map_set(tt_tickpid, _k, {?})

/def -i ~tt_tick = /test tt_exec(map_get(tt_ticker, tt_key({1})), "", 0)

;;; Removing.
;; tt_matches(map, name or pattern): the exact entry, else those the pattern matches.
/def -i tt_matches = \
  /if (map_has({1}, {2})) /result list_new({2})%; /endif%; \
  /let _keys=%; /test _keys := map_keys({1})%; \
  /let _out=%; /test _out := list_new()%; \
  /let _i=0%; \
  /while (_i < list_len(_keys)) \
    /if (list_get(_keys, _i) =/ {2}) /test list_push(_out, list_get(_keys, _i))%; /endif%; \
    /test ++_i%; \
  /done%; \
  /result _out

;; ~tt_drop <command> <kind> <map variable>
/def -i ~tt_drop = \
  /let _pat=%; /test _pat := tt_rest()%; \
  /let _list=%; /test _list := tt_matches(%{3}, _pat)%; \
  /let _i=0%; \
  /let _k=%; \
  /let _key=%; \
  /while (_i < list_len(_list)) \
    /test _k := list_get(_list, _i), _key := strcat({2}, " ", _k)%; \
    /if ({2} =~ "ticker") /test tt_stop(_k)%; /endif%; \
    /if (map_has(tt_ids, _key)) \
      /@purge -i -msimple ~tt_$[{2} =~ "alias" ? "alias" : "trig"]_$[map_get(tt_ids, _key)]%; \
    /endif%; \
    /test map_del(%{3}, _k)%; \
    /echo - #%{1}: removed {%{_k}}%; \
    /test ++_i%; \
  /done%; \
  /if (!_i) /echo -e %% #%{1}: nothing matches {%{_pat}}%; /endif

/def -i ~tt_cmd_unaction = /~tt_drop unaction action tt_action
/def -i ~tt_cmd_unalias = /~tt_drop unalias alias tt_alias
/def -i ~tt_cmd_ungag = /~tt_drop ungag gag tt_gag
/def -i ~tt_cmd_unhighlight = /~tt_drop unhighlight hl tt_hl
/def -i ~tt_cmd_unsubstitute = /~tt_drop unsubstitute sub tt_sub
/def -i ~tt_cmd_unticker = /~tt_drop unticker ticker tt_ticker
/def -i ~tt_cmd_unvariable = /~tt_drop unvariable variable tt_var

;;; #read {file}: the # commands of a TinTin file; a command goes on until the
;;; next line that starts one.
/def -i ~tt_statement = \
  /let _s=%; /test _s := tt_trim({*})%; \
  /if (_s =~ "") /return%; /endif%; \
  /if (regmatch("^#([A-Za-z0-9]+)", _s) & tt_name({P1}) !~ "") /test tt_exec(_s, "", 1)%; \
  /else /echo -e %% #read: skipped: %{_s}%; \
  /endif

/def -i ~tt_cmd_read = \
  /let _file=%; /test _file := tt_rest()%; \
  /let _h=$[tfopen(_file, "r")]%; \
  /if (_h < 0) /return%; /endif%; \
  /let _buf=%; \
  /let _line=%; \
  /let _d=0%; \
  /let _rest=%; \
  /let _comment=0%; \
  /while (tfread(_h, _line) >= 0) \
    /if (_d <= 0 & substr(tt_trim(_line), 0, 2) =~ "/*") /test _comment := 1%; /endif%; \
    /if (_comment) \
      /if (strstr(_line, "*/") >= 0) /test _comment := 0%; /endif%; \
    /else \
    /if (_d <= 0 & substr(tt_trim(_line), 0, 1) =~ char(35)) \
      /~tt_statement %{_buf}%; \
      /test _buf := ""%; \
    /endif%; \
    /test _buf := strcat(_buf, _buf =~ "" ? "" : " ", tt_trim(_line))%; \
    /test _rest := _line%; \
    /while (regmatch("[{}]", _rest)) \
      /test _d += {P0} =~ "{" ? 1 : -1, _rest := {PR}%; \
    /done%; \
    /endif%; \
  /done%; \
  /test tfclose(_h)%; \
  /~tt_statement %{_buf}
