;;; defs: trigger shorthands, finding, removing, saving, settings (spec 13).
;;; Selections of macros are sets of macro numbers, combined with set_diff()
;;; and set_union().
;;; /load -s

/load -o -q base.tf

/def -i trig = /@trigpc 0 100 %*
/def -i trigp = /@trigpc %1 100 %-1
/def -i trigc = /@trigpc 0 %1 %-1
/def -i act = /trig %*

/def -i partial = \
  /let _pattern=$(/escape ' %*)%; \
  /def -p%{hpri-0} -F -P0h -t'%{_pattern}'

;; A pattern as it is written inside -t"..." or -h"...".
/def -i ~gtf_quote = /escape " %*

;;; Selections
;; _mine of the caller: plain triggers with a whole-line attribute, no gags.
/def -i ~gtf_select_hilites = \
  /let _q=$(/~gtf_quote %*)%; \
  /let _plain=%; \
  /let _gags=%; \
  /~gtf_nums _mine -h0 -t"%{_q}"%; \
  /~gtf_nums _plain -h0 -an -t"%{_q}"%; \
  /~gtf_nums _gags -h0 -ag -t"%{_q}"%; \
  /(_mine := set_diff(set_diff(_mine, _plain), _gags))

;; _mine of the caller: partial hilites.
/def -i ~gtf_select_partials = \
  /let _q=$(/~gtf_quote %*)%; \
  /let _nums=%; \
  /(_nums := list_new())%; \
  /let _found=%; \
  /~gtf_nums _found -h0 -t"%{_q}"%; \
  /foreach _line in macro_lines(_found, 1)%; \
    /if (regmatch("^% ([0-9]+): /def (?:-[^ '\"]+ )*-P", _line)) /(list_push(_nums, {P1}))%; /endif%; \
  /done%; \
  /(_mine := set_from(_nums))

;; Lists the macros numbered in the caller's _mine, as /list does.
/def -i ~gtf_show = \
  /foreach _line in macro_lines(_mine, 1)%; \
    /echo - %{_line}%; \
  /done%; \
  /return 1

;;; Removing by exact trigger text or hook, invisible macros included.
;; Uses the caller's _q (quoted) and _pattern (as typed).
/def -i ~gtf_untrig = \
  /@purge -msimple -i %* -t"%{_q}"%; \
  /if (!{?}) /echo -e %% No trigger on %{_pattern}.%; /endif

/def -i untrig = \
  /if (!getopts("a:", "")) /return 0%; /endif%; \
  /let _pattern=%*%; \
  /let _q=$(/~gtf_quote %*)%; \
  /let _attr=%; \
  /if (opt_a !~ "") /(_attr := strcat("-a", opt_a))%; /endif%; \
  /~gtf_untrig %{_attr}%; \
  /return 0

/def -i undeft = \
  /let _pattern=%*%; \
  /let _q=$(/~gtf_quote %*)%; \
  /~gtf_untrig%; \
  /return 0

/def -i nogag = \
  /if (!{#}) \
    /set gag=off%; \
    /echo -e %% Gags disabled.%; \
    /return 0%; \
  /endif%; \
  /let _pattern=%*%; \
  /let _q=$(/~gtf_quote %*)%; \
  /~gtf_untrig -ag%; \
  /return 0

;; Triggers on the pattern whose attribute is neither none nor a gag.
/def -i nohilite = \
  /if (!{#}) \
    /set hilite=off%; \
    /echo -e %% Hilites disabled.%; \
    /return 0%; \
  /endif%; \
  /let _pattern=%; \
  /(_pattern := {*})%; \
  /let _mine=%; \
  /(_mine := list_new())%; \
  /let _attrs=%; \
  /foreach _macro in macro_query(map_new("trigger", _pattern, "hook", ""))%; \
    /(_attrs := map_get(_macro, "attrs"))%; \
    /if (_attrs !~ "" & _attrs !~ "n" & strchr(_attrs, "g") < 0) \
      /(list_push(_mine, map_get(_macro, "id")))%; \
    /endif%; \
  /done%; \
  /if (list_len(_mine)) /(macro_delete(_mine))%; \
  /else /echo -e %% No trigger on %*.%; \
  /endif%; \
  /return 0

/def -i unhook = \
  /let _event=%1%; \
  /if ({#} < 2) \
    /@purge -i -h"%{_event}"%; \
  /else \
    /let _q=$(/~gtf_quote %-1)%; \
    /@purge -msimple -i -h"%{_event} %{_q}"%; \
  /endif%; \
  /if (!{?}) /echo -e %% No hook on %{*}.%; /endif%; \
  /return 0

;;; Tests
/def -i ismacro = \
  /if (!{#}) /return 0%; /endif%; \
  /let _last=0%; \
  /@list -s -i %* %| /~gtf_read_last%; \
  /return _last

/def -i ~gtf_read_last = \
  /let _entry=%; \
  /foreach _line in gtf__lines("i")%; \
    /(_entry := gtf__listed(_line))%; \
    /if (list_len(_entry)) /(_last := list_get(_entry, 0))%; /endif%; \
  /done

/def -i isvar = /return {#} > 0 & var_exists({1})

;;; Listing and purging
/def -i listdef = /@list %*

/def -i ~gtf_families = \
  /foreach _verb in words("list purge")%; \
    /foreach _kind,_flags in map_new("trig","-h0 -an", "gag","-h0 -ag")%; \
      /def -i %{_verb}%{_kind} = /@%{_verb} %{_flags} -t"$$(/~gtf_quote %%*)"%; \
    /done%; \
    /def -i %{_verb}bind = /@%{_verb} -b"$$(/~gtf_quote %%*)"%; \
    /def -i %{_verb}hook = /@%{_verb} -h"%%*"%; \
  /done
/~gtf_families
/undef ~gtf_families

/def -i listfullhilite = \
  /let _mine=%; \
  /~gtf_select_hilites %*%; \
  /~gtf_show

/def -i listpartial = \
  /let _mine=%; \
  /~gtf_select_partials %*%; \
  /~gtf_show

/def -i listhilite = \
  /listfullhilite %*%; \
  /listpartial %*

/def -i purgehilite = \
  /let _mine=%; \
  /~gtf_select_hilites %*%; \
  /~gtf_drop

/def -i purgedeft = /@purge -h0 -t"$(/~gtf_quote %*)" ?*

;; Named macros with no hook and no key.
/def -i purgedef = \
  /let _mine=%; \
  /let _bound=%; \
  /let _glob=%{*-?*}%; \
  /~gtf_nums _mine -h0 %{_glob}%; \
  /~gtf_nums _bound -h0 -b"" %{_glob}%; \
  /(_mine := set_diff(_mine, _bound))%; \
  /~gtf_drop

;;; Saving and loading
;; /~def_file_command <verb> <name> <STEM> [options] defines /<verb><name>
;; [file], which is /<verb> of the file, by default ${<STEM>FILE}.
/def -i ~def_file_command = \
  /if ({1} =~ "load") \
    /def -i %{1}%{2} = /@%{1} %%{1-$${%{3}FILE}} %{-3}%; \
  /else \
    /def -i %{1}%{2} = /@%{1} %%{*-$${%{3}FILE}} %{-3}%; \
  /endif

/def -i ~gtf_file_commands = \
  /foreach _name,_stem in map_new("def","MACRO", "hilite","HILITE", "gag","GAG", "trig","TRIG", \
      "bind","BIND", "hook","HOOK", "world","WORLD")%; \
    /~def_file_command load %{_name} %{_stem}%; \
  /done
/~gtf_file_commands
/undef ~gtf_file_commands

/~def_file_command save gag GAG -h0 -ag -t""
/~def_file_command save trig TRIG -h0 -an -t""
/~def_file_command save bind BIND -b""

;; Writes the definitions numbered in the caller's set _mine to _file, all at
;; once. tfopen() is the check that the file can be written, and its message.
/def -i ~gtf_write = \
  /let _h=$[tfopen(_file, "w")]%; \
  /if (_h < 0) /return 0%; /endif%; \
  /(tfclose(_h))%; \
  /echo -e %% Writing macros to %{_file}%; \
  /(file_write(_file, macro_lines(_mine)))%; \
  /return 1

;; Named macros without trigger, hook or key.
/def -i savedef = \
  /let _file=%{*-${MACROFILE}}%; \
  /let _mine=%; \
  /let _other=%; \
  /~gtf_nums _mine -h0 ?*%; \
  /~gtf_nums _other -h0 -t"" ?*%; \
  /(_mine := set_diff(_mine, _other))%; \
  /~gtf_nums _other -h0 -b"" ?*%; \
  /(_mine := set_diff(_mine, _other))%; \
  /~gtf_write

;; Every macro that has a hook.
/def -i savehook = \
  /let _file=%{*-${HOOKFILE}}%; \
  /let _mine=%; \
  /let _plain=%; \
  /~gtf_nums _mine%; \
  /~gtf_nums _plain -h0%; \
  /(_mine := set_diff(_mine, _plain))%; \
  /~gtf_write

;; Full hilites, then partial ones.
/def -i savehilite = \
  /let _file=%{*-${HILITEFILE}}%; \
  /let _mine=%; \
  /let _full=%; \
  /~gtf_select_hilites%; \
  /(_full := _mine)%; \
  /~gtf_select_partials%; \
  /(_mine := set_union(_full, _mine))%; \
  /~gtf_write

;;; Page and whisper highlighting (DEF-60 to DEF-63)
;; A name, "whispers", maybe a comma, the quoted words, maybe "to" someone.
/def -i hilite_whisper = \
  /nohilite_whisper%; \
  /def -i -p2 -ah -mregexp -t'^[^ ]+ whispers,? ".*"( ?to [^ ]+| )?$$' ~hilite_whisper
/def -i nohilite_whisper = /@purge -msimple -i ~hilite_whisper

;; The five forms of a page, one alternative each.
/def -i hilite_page = \
  /nohilite_page%; \
  /def -i -p2 -ah -mregexp -t'(?i)^(The message was: |In a page-pose|[^ ]+ pages( from .*)?[,:] |You sense that [^ ]+ is looking for you in )' ~hilite_page
/def -i nohilite_page = /@purge -msimple -i ~hilite_page

;;; Settings shorthands
/def -i ~gtf_settings = \
  /foreach _name in words("background bamf borg clearfull cleardone insert login lp lpquote quiet quitdone redef shpause sockmload sub visual gpri hpri isize ptime wrapspace")%; \
    /def -i %{_name} = /@set %{_name}=%%*%%; /return 1%; \
  /done
/~gtf_settings
/undef ~gtf_settings

/def -i reply = /set borg=%*
/def -i nolog = /@log OFF
/def -i nowrap = /@set wrap=off
/def -i nologin = /@set login=off
/def -i noquiet = /@set quiet=off

/def -i wrap = \
  /if (regmatch("^[0-9]", {1})) \
    /@set wrapsize=%1%; \
    /@set wrap=on%; \
  /else \
    /@set wrap=%*%; \
  /endif

;; The hint is for a TAB that still pages.
/def -i more = \
  /if (tolower({1}) =~ "on" | {1} =~ "1") \
    /let _tab=%; \
    /(_tab := macro_query(map_new("name", "key_tab")))%; \
    /if (list_len(_tab) & strstr(map_get(list_get(_tab, 0), "body"), "/dokey_page") >= 0) \
      /echo -e %% "More" paging enabled.  Use TAB to scroll.%; \
    /endif%; \
  /endif%; \
  /@set more=%*
