;;; charset: answering a game's character set menu (spec 51, CHS-0x).
;;; The client supplies /charset_menu <world> <charset>, which sets the
;;; connection's encoding and returns 0 if the world does not allow it.
;;; Game text is only ever data here: it is read through {*}, never put into
;;; a definition or a command line.
;;; A connection is watched by a trigger and a prompt hook named after its
;;; world, both gone when the watch ends.
;;; /load -s

/load -o -q base.tf

;; By world: what has been seen (a map of its own for each).
/if (gtf_cs =~ "") /(gtf_cs := map_new())%; /endif

;;; The patterns, matched in the line or prompt in lower case. A value of your
;;; own stands; they are read with gtf__setting. gtf_cs_re_option finds a numbered option (its number in the
;;; first group); _utf8, _koi8 and _gbk name a set at its start; _hint is a
;;; prompt's default answer and _range the numbers it takes, neither of them an
;;; option; _ask is a question about the set; _big5 is Big5 named, _big5_yesno and _big5_using a
;;; yes/no question about it, _big5_choose a choice between GB and Big5.
/if (gtf_cs_re_option =~ "") /test gtf_cs_re_option := "(?<![0-9a-z])(?<!big-)(?<!big )(?<!utf-)(?<!koi-)(?<!koi8-)\\[?([0-9][0-9]?)\\]? *(?:[).:=-]| for ) *"%; /endif
/if (gtf_cs_re_utf8 =~ "") /test gtf_cs_re_utf8 := "^utf-?8(?![a-z0-9])"%; /endif
/if (gtf_cs_re_koi8 =~ "") /test gtf_cs_re_koi8 := "^koi-?8(-?r)?(?![a-z0-9])"%; /endif
/if (gtf_cs_re_gbk =~ "") /test gtf_cs_re_gbk := "^(gbk?|gb ?2312|gb18030)(?![a-z0-9])"%; /endif
/if (gtf_cs_re_hint =~ "") /test gtf_cs_re_hint := "(?<![a-z])(?:enter|return|default) *(?:=|:|is|for)? *[0-9][0-9]?(?![0-9]) *(?:[\\])>]|(?=[:?>]? *$))"%; /endif
/if (gtf_cs_re_range =~ "") /test gtf_cs_re_range := "[\\[(] *[0-9][0-9]? *- *[0-9][0-9]? *[\\])]"%; /endif
/if (gtf_cs_re_ask =~ "") /test gtf_cs_re_ask := "charset|character set|code ?page|encoding|keytable|kodirov|choose|select one|you select"%; /endif
/if (gtf_cs_re_big5 =~ "") /test gtf_cs_re_big5 := "big-?5"%; /endif
/if (gtf_cs_re_big5_yesno =~ "") /test gtf_cs_re_big5_yesno := "[\\[(] *(?:y|yes) *[/|] *(?:n|no) *[\\])]"%; /endif
/if (gtf_cs_re_big5_using =~ "") /test gtf_cs_re_big5_using := "using|font|code"%; /endif
/if (gtf_cs_re_big5_choose =~ "") /test gtf_cs_re_big5_choose := "(select|input|choose).*(gb.*big-?5|big-?5.*gb)|(gb( code)? *(or|/) *big-?5|big-?5( code)? *(or|/) *gb)( code)?[\\])]* *[?:] *>? *$|^[^a-z0-9]*(gb( code)? *(or|/) *big-?5|big-?5( code)? *(or|/) *gb)( code)?[^a-z0-9]*$"%; /endif

/def -i -F -q -pmaxpri -h'CONNECT' ~gtf_cs_connect = /~gtf_cs_start %1

/def -i ~gtf_cs_start = \
  /if (gtf__setting("charset_menu") =~ "off" | !gtf__command("charset_menu")) \
    /return 0%; \
  /endif%; \
  /let _world=%1%; \
  /~gtfrt_cs_stop %{_world}%; \
  /set gtf_cs_serial=$[gtf_cs_serial + 1]%; \
  /(map_set(gtf_cs, _world, map_new("serial",gtf_cs_serial, "count",0, "gap",0, "previous","")))%; \
  /let _safe=$[gtf__inert(_world)]%; \
  /def -i -F -q -pmaxpri -w'%{_world}' -mregexp -t'' ~gtfrt_cs_line_%{_world} = \
    /~gtfrt_cs_read %{_safe} 0 %%{*}%; \
  /def -i -F -q -pmaxpri -w'%{_world}' -h'PROMPT *' ~gtfrt_cs_prompt_%{_world} = \
    /~gtfrt_cs_read %{_safe} 1 %%{*}%; \
  /let _wait=$[gtf__setting("cs_wait")]%; \
  /repeat -%{_wait-30} 1 /~gtfrt_cs_expire $[gtf__inert(_safe)] %{gtf_cs_serial}

/def -i ~gtfrt_cs_stop = \
  /let _world=%1%; \
  /@purge -i -msimple ~gtfrt_cs_line_%{_world}%; \
  /@purge -i -msimple ~gtfrt_cs_prompt_%{_world}%; \
  /(map_del(gtf_cs, _world))

;; An old watch's timer leaves a newer watch alone.
/def -i ~gtfrt_cs_expire = \
  /if (map_has(gtf_cs, {1}) & map_get(map_get(gtf_cs, {1}), "serial") == {2}) \
    /~gtfrt_cs_stop %1%; \
  /endif

;; /~gtfrt_cs_read <world> <1 at a prompt, else 0> <line or prompt>. Only a
;; prompt is answered. A numbered menu is counted, and forgotten once more than
;; two ordinary lines have followed it (_gap). Only a question with no menu of
;; its own is answered as Big5's.
/def -i ~gtfrt_cs_read = \
  /let _world=%1%; \
  /if (!map_has(gtf_cs, _world)) /return 0%; /endif%; \
  /let _seen=%; \
  /let _text=%; \
  /let _prompt=%2%; \
  /(_seen := map_get(gtf_cs, _world), _text := tolower({-2}))%; \
  /let _hint=0%; \
  /while (regmatch(gtf__setting("cs_re_hint"), _text)) \
    /(_text := strcat({PL}, " ", {PR}), _hint := 1)%; \
  /done%; \
  /while (regmatch(gtf__setting("cs_re_range"), _text)) \
    /(_text := strcat({PL}, " ", {PR}))%; \
  /done%; \
  /let _options=0%; \
  /~gtf_cs_options%; \
  /let _bare=$[_options == 0 & !regmatch("\\p{L}", _text)]%; \
  /if (_bare) \
    /if (!_prompt) /return 0%; /endif%; \
    /(_text := strcat(map_get(_seen, "previous"), " ", _text))%; \
  /endif%; \
  /let _asks=$[regmatch(gtf__setting("cs_re_ask"), _text) > 0]%; \
  /let _gap=$[map_get(_seen, "gap")]%; \
  /if (_options > 0 | (!_prompt & (_hint | _asks))) \
    /(_gap := 0)%; \
  /elseif (!_prompt) \
    /if (++_gap > 2) \
      /(_seen := map_new("serial",map_get(_seen, "serial"), "count",0, "gap",0, "previous",""), _gap := 0)%; \
    /endif%; \
  /endif%; \
  /let _count=$[map_get(_seen, "count") + _options]%; \
  /if (_count < 2 & _prompt & regmatch(gtf__setting("cs_re_big5"), _text)) \
    /~gtf_cs_big5%; \
    /if (!map_has(gtf_cs, _world)) /return 1%; /endif%; \
  /endif%; \
  /if (_prompt & _count >= 2 & (_options == 0 | _options >= 2)) \
    /if (_asks | (_gap == 0 & (_hint | (_bare & map_has(_seen, "GBK") & map_has(_seen, "Big5"))))) \
      /~gtf_cs_answer%; \
      /return %?%; \
    /endif%; \
  /endif%; \
  /(map_set(_seen, "previous", _text), map_set(_seen, "count", _count), map_set(_seen, "gap", _gap), map_set(gtf_cs, _world, _seen))

;; The numbered options of the caller's _text: counted in _options, and the
;; number of each set we know kept in the caller's _seen.
/def -i ~gtf_cs_options = \
  /let _rest=%; \
  /let _number=%; \
  /(_rest := _text)%; \
  /while (regmatch(gtf__setting("cs_re_option"), _rest)) \
    /(_number := {P1}, _rest := {PR}, ++_options)%; \
    /if (regmatch(gtf__setting("cs_re_utf8"), _rest)) /(map_set(_seen, "UTF-8", _number))%; \
    /elseif (regmatch(gtf__setting("cs_re_koi8"), _rest)) /(map_set(_seen, "KOI8-R", _number))%; \
    /elseif (regmatch(gtf__setting("cs_re_gbk"), _rest)) /(map_set(_seen, "GBK", _number))%; \
    /elseif (regmatch(gtf__setting("cs_re_big5"), _rest) & strstr(_rest, "big") == 0) /(map_set(_seen, "Big5", _number))%; \
    /endif%; \
  /done

;; Questions that offer Big5 are answered with GBK.
/def -i ~gtf_cs_big5 = \
  /if (regmatch(gtf__setting("cs_re_big5_yesno"), _text) & regmatch(gtf__setting("cs_re_big5_using"), _text)) \
    /~gtf_cs_try GBK $[regmatch("[\\[(] *yes", _text) ? "no" : "n"]%; \
  /elseif (regmatch(gtf__setting("cs_re_big5_choose"), _text)) \
    /~gtf_cs_try GBK gb%; \
  /endif

;; The sets we read, best first; one the client refuses is passed over.
/def -i ~gtf_cs_answer = \
  /foreach _charset in words("UTF-8 KOI8-R GBK")%; \
    /if (map_has(_seen, _charset)) \
      /~gtf_cs_try %{_charset} $[map_get(_seen, _charset)]%; \
      /if (!map_has(gtf_cs, _world)) /return 1%; /endif%; \
    /endif%; \
  /done%; \
  /return 0

;; /~gtf_cs_try <charset> <answer>: one answer for each connection.
/def -i ~gtf_cs_try = \
  /charset_menu %{_world} %1%; \
  /if (!{?}) /return 0%; /endif%; \
  /@send -w"%{_world}" - %2%; \
  /echo -w%{_world} -e %% Character set menu: answered %2 and set %1. (/set gtf_charset_menu=off stops this.)%; \
  /~gtfrt_cs_stop %{_world}%; \
  /return 1
