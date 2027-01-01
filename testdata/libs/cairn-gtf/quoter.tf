;;; quoter: repeat definitions, files and output to the current world
;;; (spec 41, TOL-2x). /quote does the repeating.
;;; /load -s

/load -o -q base.tf
/load -o -q io.tf

;; /~gtf_prefix <variable> <given words...>: the caller's _prefix is the
;; given words, else that variable, else ":|".
/def -i ~gtf_prefix = \
  /eval /@test _prefix := %1%; \
  /if ({#} > 1) /(_prefix := {-1})%; /endif%; \
  /if (_prefix =~ "") /(_prefix := ":|")%; /endif

;; The prefix as /quote's leading text, where ' ! and ` would name a source.
/def -i gtf__quote_prefix = /return escape(strcat(char(39), "!`"), strcat({1}, " "))

;; /_qdef <listing line>: sends the definition after the caller's _prefix.
/def -i _qdef = \
  /let _entry=%; \
  /(_entry := gtf__listed({*}))%; \
  /if (list_len(_entry)) /(send(strcat(_prefix, " ", list_get(_entry, 1))))%; /endif

/def -i qdef = \
  /let _prefix=%; \
  /~gtf_prefix qdef_prefix %{-L}%; \
  /let _line=$(/@list -i -msimple %{L})%; \
  /_qdef %{_line}

/def -i ~gtf_send_lines = \
  /foreach _line in gtf__lines("i")%; \
    /(send(strcat(_prefix, " ", _line)))%; \
  /done

/def -i qworld = \
  /let _prefix=%; \
  /~gtf_prefix qworld_prefix %{-L}%; \
  /@listworlds -msimple %{L} %| /~gtf_send_lines

/def -i qfile = \
  /let _prefix=%; \
  /~gtf_prefix qfile_prefix %{-L}%; \
  /let _lead=$[gtf__quote_prefix(_prefix)]%; \
  /quote -S -dsend %{_lead}'"%{L}"

/def -i qtf = \
  /let _prefix=%; \
  /~gtf_prefix qtf_prefix%; \
  /(send(strcat(_prefix, "` ", {*})))%; \
  /let _lead=$[gtf__quote_prefix(_prefix)]%; \
  /quote -S -dsend %{_lead}`%{*}

;; The reply is collected unseen, then repeated after the command.
/def -i qmud = \
  /if (!getopts("w:", "")) /return 0%; /endif%; \
  /let _world=$[fg_world()]%; \
  /if (opt_w !~ "" & tolower(opt_w) !~ tolower(_world)) \
    /echo -e %% qmud: only the current world can be captured so far%; \
    /return 0%; \
  /endif%; \
  /let _prefix=%{qmud_prefix-:|}%; \
  /let _command=%; \
  /(_command := {*})%; \
  /let _reply=%; \
  /await _reply := op_capture(_command)%; \
  /if (!{?}) \
    /echo -e %% qmud: $[map_get(_reply, "reason")]%; \
    /return 0%; \
  /endif%; \
  /(send(strcat(_prefix, " ", _world, "> ", _command)))%; \
  /foreach _line in map_get(_reply, "result")%; \
    /(send(strcat(_prefix, " ", _line)))%; \
  /done

;; Last, as a file loading stops here without a shell (TOL-24).
/if (!features("process") | gtf__handheld()) /exit%; /endif
/def -i qsh = \
  /let _prefix=%; \
  /~gtf_prefix qsh_prefix%; \
  /(send(strcat(_prefix, "! ", {*})))%; \
  /let _lead=$[gtf__quote_prefix(_prefix)]%; \
  /quote -S -dsend %{_lead}!%{*}
