;;; kb-emacs: Emacs's editing keys over the library's own (spec 20-keys, SKY-76).
;;; Not loaded unless asked for:  /require kb-emacs.tf
;;; Bindings of your own stay, and so do the front end's panel keys.
;;; /load -s

/load -o -q base.tf
/load -o -q kbbind.tf
/load -o -q kbregion.tf

;;; Kill and yank. The killed text shares the region's paste buffer, and kills
;;; that follow each other make one piece of text.

;; /gtf__emacs_kill <offset>: kills from the cursor to the offset.
/def -i gtf__emacs_kill = \
  /let _to=$[{1}]%; \
  /let _at=$[kbpoint()]%; \
  /if (_to == _at) /return 0%; /endif%; \
  /let _low=$[_to < _at ? _to : _at]%; \
  /let _high=$[_to < _at ? _at : _to]%; \
  /let _text=%; \
  /(_text := gtf__between(_low, _high))%; \
  /if (gtf_emacs_killed =~ strcat(kbhead(), char(1), kbtail())) \
    /(_text := _to < _at ? strcat(_text, gtf_kb_paste) : strcat(gtf_kb_paste, _text))%; \
  /endif%; \
  /(gtf_kb_paste := _text, gtf__splice(_low, _high, ""))%; \
  /(gtf_emacs_killed := strcat(kbhead(), char(1), kbtail()))

/def -i gtf__emacs_kill_line = /gtf__emacs_kill $[kblen()]
/def -i gtf__emacs_kill_word = /gtf__emacs_kill $[gtf__word_offset(gtf__times())]
/def -i gtf__emacs_backward_kill_word = /gtf__emacs_kill $[gtf__word_offset(-gtf__times())]

;;; The mark. C-w cuts the region once a mark has been set, and until then
;;; deletes the word before the cursor, as a shell does.

/def -i gtf__emacs_set_mark = \
  /kb_set_mark%; \
  /set gtf_emacs_marked=1

;; The whole line, the cursor at its start.
/def -i gtf__emacs_mark_all = \
  /(kbgoto(kblen()))%; \
  /gtf__emacs_set_mark%; \
  /(kbgoto(0))

/def -i gtf__emacs_cut = \
  /if (gtf_emacs_marked) \
    /set gtf_emacs_marked=0%; \
    /kb_cut_region%; \
  /else /dokey_bword%; \
  /endif

/def -i gtf__emacs_copy = \
  /set gtf_emacs_marked=0%; \
  /kb_copy_region

;; /~gtf_emacs_case <function>: over the region.
/def -i ~gtf_emacs_case = \
  /let _ends=%; \
  /(_ends := gtf__region())%; \
  /let _text=%; \
  /(_text := gtf__between(list_get(_ends, 0), list_get(_ends, 1)))%; \
  /(gtf__splice(list_get(_ends, 0), list_get(_ends, 1), %{1}(_text)))

/def -i gtf__emacs_abort = \
  /set gtf_emacs_marked=0%; \
  /set kbnum=%; \
  /@beep 1

;;; The bindings.

;; Each takes the place of the library's own binding of its keys. It is then no
;; longer counted as a default, so that a keyboard style leaves it alone.
/def -i ~gtf_attach_kb_emacs = \
  /if (gtf__keylevel() !~ "full") /return 0%; /endif%; \
  /foreach _seq,_command in map_new( \
    "^B","/dokey_left", "^F","/dokey_right", "^A","/key_home", "^E","/key_end", \
    "^P","/kb_up_or_recallb", "^N","/kb_down_or_recallf", "^[b","/dokey_wleft", "^[f","/dokey_wright", \
    "^[<","/dokey_recallbeg", "^[>","/dokey_recallend", "^[p","/dokey_searchb", "^[n","/dokey_searchf", \
    "^R","/key_ctrl_r", "^S","/dokey_searchf", \
    "^D","/key_delete", "^K","/gtf__emacs_kill_line", "^[d","/gtf__emacs_kill_word", \
    "^[^?","/gtf__emacs_backward_kill_word", "^[^H","/gtf__emacs_backward_kill_word", \
    "^@","/gtf__emacs_set_mark", "^W","/gtf__emacs_cut", "^[w","/gtf__emacs_copy", \
    "^Y","/kb_paste_buffer", \
    "^[u","/kb_upcase_word", "^[l","/kb_downcase_word", "^[c","/kb_capitalize_word", \
    "^T","/kb_transpose_chars", "^[ ","/kb_collapse_space", \
    "^[.","/kb_last_argument", "^[_","/kb_last_argument", \
    "^V","/dokey_page", "^[v","/dokey_pageback", "^L","/dokey_redraw", "^Q","/dokey_lnext", \
    "^G","/gtf__emacs_abort", \
    "^Xh","/gtf__emacs_mark_all", "^X^U","/~gtf_emacs_case toupper", "^X^L","/~gtf_emacs_case tolower", \
    "^X^?","/kb_backward_kill_line", "^X[","/dokey_pageback", "^X]","/dokey_page")%; \
    /let _old=%; \
    /foreach _binding in macro_query(map_new("bind", _seq))%; /(_old := map_get(_binding, "body"))%; /done%; \
    /if (_old !~ "" & (_old =~ map_get(gtf_bindings, _seq, "") | _old =~ "/dokey_bword" | _old =~ "/dokey_lnext")) \
      /@purge -i -msimple -b"%{_seq}"%; \
    /endif%; \
    /if (!gtf__taken(_seq)) \
      /(bind_unbound(_seq, _command), map_del(gtf_bindings, _seq))%; \
    /endif%; \
  /done

/if (!gtf__defined("key_ctrl_r")) /def -i key_ctrl_r = /dokey_searchb%; /endif
/~gtf_on_keyboard ~gtf_attach_kb_emacs

;; Bound already? Then over again, so that /defaultkeys off takes these too.
/if (gtf_keys_level !~ "") \
  /~gtf_unbind_keys%; \
  /set gtf_rekeying=1%; \
  /gtf_bind_keys%; \
  /unset gtf_rekeying%; \
/endif
