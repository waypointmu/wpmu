;;; activity_status: each background world's unseen lines in the status bar
;;; (spec 31, ACT-2x). Loaded only by /require.
;;; /require activity_status.tf

/require -q tfstatus.tf
/require -q textencode.tf

;; The worlds that may have unseen lines, oldest first, as encoded words.
/set gtf_act_order=
/set activity_status=

/def -i gtf__act_note = \
  /let _enc=$[textencode({*})]%; \
  /if (strstr(strcat(" ", gtf_act_order, " "), strcat(" ", _enc, " ")) < 0) \
    /set gtf_act_order=%{gtf_act_order} %{_enc}%; \
  /endif

/def -i gtf__act_forget = \
  /let _enc=$[textencode({*})]%; \
  /let _rest=%{gtf_act_order}%; \
  /let _keep=%; \
  /while (regmatch("[^ ]+", _rest)) \
    /let _word=%{P0}%; \
    /let _rest=%{PR}%; \
    /if (_word !~ _enc) /let _keep=%{_keep} %{_word}%; /endif%; \
  /done%; \
  /set gtf_act_order=%{_keep}%; \
  /unset activity_color_%{_enc}

;; A word is a capital with the small letters after it, or a run of small
;; letters. While the text is too long the last word of two letters or more
;; loses its last one; then punctuation goes, first first. Letters without
;; case and digits stay.
/def -i status_abbr = \
  /let _width=$[{1} + 0]%; \
  /let _text=%{-1}%; \
  /while (strlen(_text) > _width & \
          regmatch("^(.*[\p{Lu}\p{Ll}])\p{Ll}(.*)$$", _text)) \
    /let _text=$[strcat({P1}, {P2})]%; \
  /done%; \
  /while (strlen(_text) > _width & \
          regmatch("^([\p{L}\p{M}\p{N}]*)[^\p{L}\p{M}\p{N}](.*)$$", _text)) \
    /let _text=$[strcat({P1}, {P2})]%; \
  /done%; \
  /result _text

;; The columns a label gets when the field holds {1} entries.
/def -i gtf__act_width = \
  /let _field=0%; \
  /if (regmatch("(^| )activity_status(:|$$| )", status_fields())) \
    /test _field := status_width("activity_status")%; \
  /endif%; \
  /result trunc(_field / ({1} > 1 ? {1} : 1)) - 5

;; {1} the columns, then the world's name.
/def -i gtf__act_label = \
  /let _width=%{1}%; \
  /let _world=%{-1}%; \
  /if (strlen(_world) <= _width) /result _world%; /endif%; \
  /let _own=%; \
  /eval /test _own := status_abbr__$[textencode(_world)]%; \
  /if (_own !~ "") /result _own%; /endif%; \
  /result status_abbr(_width, _world)

/def -i status_label = \
  /let _count=0%; \
  /let _rest=%{gtf_act_order}%; \
  /while (regmatch("[^ ]+", _rest)) \
    /let _rest=%{PR}%; \
    /test ++_count%; \
  /done%; \
  /result gtf__act_label(gtf__act_width(_count), {*})

/def -i set_status_abbr = \
  /if ({#} < 2) /return 0%; /endif%; \
  /set status_abbr__$[textencode({-L1})]=%{L}%; \
  /return 1

/def -i unset_status_abbr = /unset status_abbr__$[textencode({*})]

/def -i update_activity = \
  /let _rest=%{gtf_act_order}%; \
  /let _order=%; \
  /let _count=0%; \
  /while (regmatch("[^ ]+", _rest)) \
    /let _word=%{P0}%; \
    /let _rest=%{PR}%; \
    /let _world=$[textdecode(_word)]%; \
    /if (nactive(_world) > 0 & _world !~ fg_world()) \
      /let _order=%{_order} %{_word}%; \
      /test ++_count%; \
    /endif%; \
  /done%; \
  /set gtf_act_order=%{_order}%; \
  /let _width=$[gtf__act_width(_count)]%; \
  /let _text=%; \
  /let _rest=%{_order}%; \
  /while (regmatch("[^ ]+", _rest)) \
    /let _word=%{P0}%; \
    /let _rest=%{PR}%; \
    /let _world=$[textdecode(_word)]%; \
    /let _entry=$[strcat(is_connected(_world) ? "" : "!", \
      gtf__act_label(_width, _world), ":", nactive(_world))]%; \
    /let _color=%; \
    /eval /test _color := activity_color_%{_word}%; \
    /if (_color !~ "") /test _entry := decode_attr(_entry, _color, 0)%; /endif%; \
    /if (_text !~ "") /test _text := strcat(_text, " ")%; /endif%; \
    /test _text := strcat(_text, _entry)%; \
  /done%; \
  /test activity_status := _text

;; For a trigger of a background world: colour that world's entry.
/def -i activity_color = \
  /let _world=${world_name}%; \
  /if (_world =~ "" | _world =~ fg_world()) /return 0%; /endif%; \
  /let _enc=$[textencode(_world)]%; \
  /let _old=%; \
  /eval /test _old := activity_color_%{_enc}%; \
  /set activity_color_%{_enc}=$[_old =~ "" ? {*} : strcat(_old, ",", {*})]%; \
  /gtf__act_note %{_world}%; \
  /update_activity

/def -i -F -q -pmaxpri -h'BGTEXT' gtf__act_bgtext = \
  /gtf__act_note %{*}%; /update_activity

/def -i -F -q -pmaxpri -h'DISCONNECT' gtf__act_dropped = \
  /gtf__act_note ${world_name}%; /update_activity

/def -i -F -q -pmaxpri -h'CONNECT' gtf__act_connected = /update_activity

/def -i -F -q -pmaxpri -h'WORLD' gtf__act_visit = \
  /gtf__act_forget %{*}%; /update_activity

/def -i -F -q -pmaxpri -h'RESIZE' gtf__act_resize = /update_activity

/set status_var_activity_status=(activity_status =~ "") ? "" : strcat("(", activity_status, ")")

/status_add -c @more:8:rB :1 @world:11 :1 activity_status :1 @read:6 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5
