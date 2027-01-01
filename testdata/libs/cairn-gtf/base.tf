;;; base: values, logic, loops, words, strings (spec 10-base).
;;; /:, /true, /false, /loaded and /require are engine built-ins.
;;; /load -s

;; Loaded as a library (-lib), the helpers are hidden from the lanes below it:
;; macros ~gtf_* and functions gtf__* (a function name cannot start with
;; "~"). A macro that a command creates while running, or that such a macro
;; calls, is named ~gtfrt_*: it belongs to the user, who must be able to
;; define and reach it. Variables stay readable, since a library command run by a lower lane
;; reads them with that lane's authority. gtf_private=0, set before loading, turns that
;; off; gtf_private=1 asks for it without -lib.
/def -i ~gtf_protect = \
  /if (gtf_private =~ "0" | (gtf_private !~ "1" & current_lib() =~ "")) \
    /return 0%; \
  /endif%; \
  /try%; \
    /protect -l private gtf__* ~gtf_*%; \
  /catch%; \
  /endtry
/~gtf_protect
/undef ~gtf_protect

;; A macro of exactly this name exists.
/def -i gtf__defined = /return list_len(macro_query(map_new("name", {1}))) > 0

;;; The defaults a person may replace are defined only where they have not been,
;;; as the variables are. A stand-in of /autoload does not count: the file it
;;; names defines the macro.
;; A macro of this name is one of ours.
/def -i gtf__standin = \
  /let _m=%; \
  /(_m := macro_query(map_new("name", {1})))%; \
  /return list_len(_m) ? strstr(map_get(list_get(_m, 0), "body"), "/@loadcall ") == 0 : 0

/def -i gtf__theirs = /return gtf__defined({1}) & !gtf__standin({1})

;; %gtf_<name>, a setting of the library. A file loaded later may redefine this
;; to accept other names for the settings.
/def -i gtf__setting = \
  /let _value=%; \
  /eval /@test _value := gtf_%{1}%; \
  /result _value

;; /require_once <file>: not loaded again, however it was loaded.
/def -i require_once = /@load -o %*

;; /~gtf_default <name>: <name> becomes ~gtf_default_<name>, unless theirs.
/def -i ~gtf_default = \
  /let _from=~gtf_default_%{1}%; \
  /if (!gtf__theirs({1})) \
    /let _body=$[map_get(list_get(macro_query(map_new("name", _from)), 0), "body")]%; \
    /def -i %{1} = %{_body}%; \
  /endif%; \
  /undef %{_from}

;; The value macros hold the file names, fixed when this file loads.
/def -i ~gtf_base = \
  /if (maxpri =~ "") /set maxpri=2147483647%; /endif%; \
  /if (TINYPREFIX =~ "" & TINYSUFFIX =~ "") \
    /if (systype() =~ "unix") /set TINYPREFIX=~/tiny.%; \
    /else /set TINYPREFIX=~/%; /set TINYSUFFIX=.tf%; \
    /endif%; \
  /endif%; \
  /foreach _name,_stem in map_new("MACROFILE","macros", "HILITEFILE","hilite", "GAGFILE","gag", \
      "TRIGFILE","trig", "BINDFILE","bind", "HOOKFILE","hook", "WORLDFILE","world")%; \
    /if (!gtf__theirs(_name)) /def -i %{_name} = %{TINYPREFIX}%{_stem}%{TINYSUFFIX}%; /endif%; \
  /done%; \
  /if (!gtf__theirs("LOGFILE")) /def -i LOGFILE = tiny.log%; /endif
/~gtf_base
/undef ~gtf_base

;;; Helpers the other files share. They are functions that return lists.

;; Every line left in a stream: a tfopen() handle, or "i" for the pipe input.
/def -i gtf__lines = \
  /let _lines=%; \
  /let _line=%; \
  /(_lines := list_new())%; \
  /while (tfread({1}, _line) >= 0) /(list_push(_lines, _line))%; /done%; \
  /return _lines

;; The lines of a file; none, and no message, when it cannot be read.
/def -i gtf__file = \
  /let _lines=%; \
  /(_lines := list_new())%; \
  /try%; \
    /(_lines := file_lines({1}))%; \
  /catch%; \
    /(_lines := list_new())%; \
  /endtry%; \
  /return _lines

;; The names in a directory; none, and no message, when it cannot be listed.
/def -i gtf__dir = \
  /let _names=%; \
  /(_names := list_new())%; \
  /try%; \
    /(_names := dir_list({1}))%; \
  /catch%; \
    /(_names := list_new())%; \
  /endtry%; \
  /return _names

;; Sends the lines of the pipe input to /_grep and /_fgrep style filters:
;; /_grep <expression> keeps each line _line for which the expression is true.
;; The caller's opt_c asks for the count only.
/def -i _grep = \
  /let _hits=0%; \
  /let _keep=0%; \
  /foreach _line in gtf__lines("i")%; \
    /@test _keep := %*%; \
    /if (_keep) \
      /(++_hits)%; \
      /if (!opt_c) /(tfwrite("o", _line))%; /endif%; \
    /endif%; \
  /done%; \
  /if (opt_c) /echo - %{_hits}%; /endif%; \
  /return _hits

;;; Macro listings. These four are the only readers of /list output.

;; A listing line as list_new(number, definition); an empty list for others.
/def -i gtf__listed = \
  /if (regmatch("^% ([0-9]+): ", {1})) /return list_new({P1} + 0, {PR})%; /endif%; \
  /return list_new()

;; /~gtf_nums <var> <list options> fills the caller's <var> with the set of
;; numbers of the macros that /list would list. Nothing is written out:
;; macro_query() over thousands of macros costs more.
/def -i ~gtf_nums = \
  /let _into=%1%; \
  /let _spec=%-1%; \
  /eval /@test %%{_into} := macro_select(_spec)

;; The ids of a macro_query() answer.
/def -i gtf__ids = \
  /let _ids=%; \
  /(_ids := list_new())%; \
  /foreach _macro in {1}%; \
    /(list_push(_ids, map_get(_macro, "id")))%; \
  /done%; \
  /return _ids

;; Removes the macros numbered in the caller's set _mine.
/def -i ~gtf_drop = \
  /if (set_len(_mine)) /(macro_delete(set_items(_mine)))%; /endif

;;; Text and files

;; Writes each line of the caller's list _lines to the stream _to.
/def -i ~gtf_emit = \
  /foreach _line in _lines%; \
    /(tfwrite(_to, _line))%; \
  /done

;; Whether an argument is a variable name. A command that puts a name into text
;; it evaluates asks first: the name may have come from the game (LIB-06).
/def -i gtf__varname = \
  /if (regmatch("^[\\p{L}_][\\p{L}\\p{N}_]*$$", {1})) /return 1%; /endif%; \
  /echo -e %% illegal variable name: %{1}%; \
  /return 0

;; A text as it must be written inside a macro body to come out unchanged when
;; the body runs: data put into a definition is not script (LIB-06). Running a
;; body halves nothing: backslashes pair up, while a run of "%" or of "$" just
;; loses one character, so it gets one more. The characters are written by code
;; (92, 37, 36), so none is substituted here.
/def -i gtf__inert = \
  /let _in=%; \
  /let _out=%; \
  /let _runs=%; \
  /(_in := replace(char(92), strcat(char(92), char(92)), {1}), _out := list_new(), \
    _runs := strcat(char(37), "+|", char(92), char(36), "+"))%; \
  /while (regmatch(_runs, _in)) \
    /(list_push(_out, {PL}), list_push(_out, strcat({P0}, substr({P0}, 0, 1))), _in := {PR})%; \
  /done%; \
  /(list_push(_out, _in))%; \
  /result list_join(_out, "")

;; A text as a glob that matches only itself.
/def -i gtf__literal = /return escape(strcat("*?[]{}", char(92)), {1})

;; The host, or a script standing in for it, supplies this command or function.
/def -i gtf__command = /return gtf__defined({1}) | set_has(set_from(names("command")), {1})
/def -i gtf__function = /return gtf__defined({1}) | set_has(set_from(names("function")), {1})

;;; The library's key bindings yield, silently, to one that is already there:
;;; for the same keys, or where either sequence begins the other.

;; A sequence written with ^X, ^[ and ^?, however it was given.
/def -i gtf__keys = \
  /let _in=%; \
  /let _out=%; \
  /let _code=0%; \
  /let _raw=%; \
  /let _b=%; \
  /(_in := {1}, _out := list_new(), \
    _b := char(92), _raw := strcat(_b, "^(.)|", _b, _b, "(0x[0-9a-fA-F]+|[0-9]+)|", _b, _b, "(.)|[", _b, "x00-", _b, "x1f", _b, "x7f]"))%; \
  /while (regmatch(_raw, _in)) \
    /if ({P1} !~ "") /(_code := {P1} =~ "?" ? 127 : mod(ascii({P1}), 32))%; \
    /elseif ({P2} !~ "") /(_code := gtf__number({P2}))%; \
    /elseif ({P3} !~ "") /(_code := ascii({P3}))%; \
    /else /(_code := ascii({P0}))%; \
    /endif%; \
    /(list_push(_out, {PL}), _in := {PR}, \
      list_push(_out, _code == 127 ? "^?" : _code < 32 ? strcat("^", char(64 + _code)) : char(_code)))%; \
  /done%; \
  /(list_push(_out, _in))%; \
  /result list_join(_out, "")

;; A number as a key sequence writes it: 0x for hex, a leading 0 for octal.
/def -i gtf__number = \
  /let _digits=$[tolower({1})]%; \
  /let _base=$[substr(_digits, 0, 2) =~ "0x" ? 16 : substr(_digits, 0, 1) =~ "0" ? 8 : 10]%; \
  /let _n=0%; \
  /let _i=$[_base == 16 ? 2 : 0]%; \
  /while (_i < strlen(_digits)) \
    /(_n := _n * _base + strstr("0123456789abcdef", substr(_digits, _i, 1)), ++_i)%; \
  /done%; \
  /return _n

;; Fills the caller's sets: _taken with the sequences bound now, _heads with
;; every beginning of one. While the library loads, gtf_first_taken and
;; gtf_first_heads hold what was bound before it: its own bindings do not
;; meet each other, and reading them all again for each file is slow.
/def -i ~gtf_scan_keys = \
  /if (gtf_first =~ "1") \
    /(_taken := gtf_first_taken, _heads := gtf_first_heads)%; \
    /return 1%; \
  /endif%; \
  /(_taken := set_new(), _heads := set_new())%; \
  /let _keys=%; \
  /let _i=0%; \
  /foreach _number in macro_select('-i -b""')%; \
    /(_keys := gtf__keys(map_get(list_get(macro_query(map_new("id", _number)), 0), "bind")), \
      set_add(_taken, _keys), _i := strlen(_keys) - 1)%; \
    /while (_i > 0) /(set_add(_heads, substr(_keys, 0, _i)), --_i)%; /done%; \
  /done

;; Whether a sequence meets one of the caller's _taken. Without a scan by the
;; caller, nothing is taken.
/def -i gtf__taken = \
  /if (_taken =~ "") /return 0%; /endif%; \
  /if (set_has(_taken, {1}) | set_has(_heads, {1})) /return 1%; /endif%; \
  /let _i=$[strlen({1}) - 1]%; \
  /while (_i > 0) \
    /if (set_has(_taken, substr({1}, 0, _i))) /return 1%; /endif%; \
    /(--_i)%; \
  /done%; \
  /return 0

;; /~gtf_bind <sequence> <body>: a stock binding, unless the keys are taken.
;; A refusal by a binding this lane cannot see is silent too.
/def -i ~gtf_bind = \
  /if (gtf__taken({1})) /return 0%; /endif%; \
  /try%; \
    /def -i -b'%{1}' = %{-1}%; \
  /catch%; \
    /return 0%; \
  /endtry%; \
  /return 1

;; /~bind_if_not_bound <sequence> <body>
/def -i ~bind_if_not_bound = \
  /let _taken=%; \
  /let _heads=%; \
  /~gtf_scan_keys%; \
  /~gtf_bind %{1} %{-1}

;;; Completion (completions.tf) is for hosts other than web and mobile, and is
;;; off until /completions on.
/def -i gtf__handheld = /return gtf_platform =~ "web" | gtf_platform =~ "mobile"
/def -i gtf__completing = /return gtf_completions =~ "on" & !gtf__handheld()

;;; Which default keys there are: "full", "client" or "none". A host with no
;;; keyboard (%gtf_keyboard is 0; unset means there is one) has none, and one
;;; that edits its own input line (%gtf_own_editor is 1) only those that do not
;;; edit it. /defaultkeys sets %gtf_defaultkeys to "on" (full) or "off".
/def -i gtf__keylevel = \
  /if (gtf_defaultkeys =~ "off") /result "none"%; \
  /elseif (gtf_defaultkeys =~ "on") /result "full"%; \
  /elseif (gtf_keyboard =~ "0") /result "none"%; \
  /endif%; \
  /result gtf_own_editor =~ "1" ? "client" : "full"

;; The number the next macro gets, less one: what is bound between two marks is
;; the library's, for /defaultkeys off.
/def -i gtf__mark = \
  /def -i ~gtf_marker = x%; \
  /let _n=$[map_get(list_get(macro_query(map_new("name", "~gtf_marker")), 0), "id")]%; \
  /@undef ~gtf_marker%; \
  /return _n

;;; Key bindings wait for a keyboard. A file puts its bindings in a macro
;;; named ~gtf_attach_<file> and calls /~gtf_on_keyboard with the name. It
;;; runs at once, unless there are to be no default keys. Then it waits for the
;;; KEYBOARD hook below, or /defaultkeys.
/def -i ~gtf_on_keyboard = \
  /let _level=$[gtf__keylevel()]%; \
  /if (_level =~ "none") /return 0%; /endif%; \
  /let _from=$[gtf__mark()]%; \
  /%{1}%; \
  /set gtf_stock=%{gtf_stock} %{_from}:$[gtf__mark()]%; \
  /set gtf_keys_level=%{_level}

;; Binds what was left out. Another library's key files add their names to
;; gtf_key_parts, to be bound after these, in that order. Once bound, another
;; call changes nothing: a key the person unbound stays so.
/def -i gtf_bind_keys = \
  /let _level=$[gtf__keylevel()]%; \
  /if (_level =~ "none") \
    /echo -e %% /gtf_bind_keys: the host reports no keyboard, or /defaultkeys is off.%; \
    /return 0%; \
  /endif%; \
  /if (_level =~ gtf_keys_level) /return 1%; /endif%; \
  /foreach _part in words(strcat("kbbind kb_bash kb_emacs kbregion ", gtf_key_parts))%; \
    /if (gtf__defined(strcat("~gtf_attach_", _part))) /~gtf_on_keyboard ~gtf_attach_%{_part}%; /endif%; \
  /done%; \
  /return 1

;; Takes the library's bindings away, and no one else's.
/def -i ~gtf_unbind_keys = \
  /foreach _number in macro_select('-i -b""')%; \
    /foreach _range in words(gtf_stock)%; \
      /if (regmatch("^(.*):(.*)$$", _range) & _number > {P1} & _number < {P2}) /@undefn %{_number}%; /endif%; \
    /done%; \
  /done%; \
  /(bind_keynames(0))%; \
  /set gtf_stock=%; \
  /set gtf_keys_level=

;; /defaultkeys [on|off|auto]
/def -i defaultkeys = \
  /if (!{#}) /echo -e %% Default keys: %{gtf_defaultkeys-auto} ($[gtf__keylevel()]).%; /return 1%; /endif%; \
  /if ({*} !~ "on" & {*} !~ "off" & {*} !~ "auto") \
    /echo -e %% usage: /defaultkeys [on|off|auto]%; \
    /return 0%; \
  /endif%; \
  /set gtf_defaultkeys=%{*}%; \
  /let _level=$[gtf__keylevel()]%; \
  /if (_level !~ gtf_keys_level) \
    /~gtf_unbind_keys%; \
    /if (_level !~ "none") /set gtf_rekeying=1%; /gtf_bind_keys%; /unset gtf_rekeying%; /endif%; \
  /endif%; \
  /return 1

;; Fall-through at the highest priority, so that the person's own hooks on the
;; event run as well and cannot stand in its way.
/def -i -F -q -pmaxpri -h'KEYBOARD attached' ~gtf_keyboard_hook = \
  /if (gtf__keylevel() !~ "none") /gtf_bind_keys%; /endif

;;; Logic
/def -i not = \
  /if ({#}) \
    /eval %{*}%; \
    /return !%?%; \
  /endif%; \
  /return 1

/def -i expr = /result %{*}

/def -i toggle = \
  /if (!gtf__varname({1})) /return 0%; /endif%; \
  /eval /@test %%{1} := !%%{1}%; \
  /eval /return %%{1}

;; A bound is a number or a variable name. The body is the text after the
;; bounds, evaluated on every pass; /for_range does that without reading the
;; text again.
/def -i for = \
  /if (!gtf__varname({1})) /return 0%; /endif%; \
  /let _for_min=0%; \
  /let _for_max=0%; \
  /eval /@test _for_min := (%%{2}), _for_max := (%%{3})%; \
  /@for_range %{1} $[trunc(_for_min)] $[trunc(_for_max)] %-3%; \
  /return %?

;;; Words and strings
/def -i first = /result {1}
/def -i rest = /result {-1}
/def -i last = /result {L}
/def -i all_but_last = /result {-L}

/def -i nth = \
  /let _n=$[trunc({1})]%; \
  /if (_n > 0) \
    /shift%; \
    /eval /result {%%{_n}}%; \
  /endif

;; Sets %P1 and %P2 for the caller.
/def -i split = /@test regmatch("^ *([^=]*?) *(?:= *(.*?))? *$$", {*})

;; One replacement per character to escape, the backslash first.
/def -i escape = \
  /let _chars=%1%; \
  /let _char=%; \
  /let _out=%; \
  /(_out := replace(char(92), strcat(char(92), char(92)), {-1}))%; \
  /while (strlen(_chars)) \
    /(_char := substr(_chars, 0, 1), _chars := replace(_char, "", _chars))%; \
    /if (_char !~ char(92)) /(_out := replace(_char, strcat(char(92), _char), _out))%; /endif%; \
  /done%; \
  /result _out

/def -i replace = /result replace({1}, {2}, {-2})
