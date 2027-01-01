;;; kb-bash: the line-editing keys of bash (and of tf), over the library's own
;;; (spec 20-keys). Not loaded unless asked for:  /require kb-bash.tf
;;; Bindings of your own stay.
;;; /load -s

/load -o -q base.tf
/load -o -q kbbind.tf

;; /~gtf_keyset: binds each of gtf_keyset (sequence to command) where
;; nothing but the library's own is. A host that edits its own line gets only the keys that
;; change world.
/def -i ~gtf_keyset = \
  /let _client=$[gtf__keylevel() =~ "client"]%; \
  /foreach _seq,_command in gtf_keyset%; \
    /let _old=%; \
    /foreach _binding in macro_query(map_new("bind", _seq))%; /(_old := map_get(_binding, "body"))%; /done%; \
    /if (!_client | regmatch("^/dokey_socket", _command)) \
      /if (_old !~ "" & (_old =~ map_get(gtf_bindings, _seq, "") | _old =~ "/dokey_lnext")) \
        /@purge -i -msimple -b"%{_seq}"%; \
      /endif%; \
      /if (!gtf__taken(_seq)) \
        /(bind_unbound(_seq, _command), map_set(gtf_bindings, _seq, _command))%; \
      /endif%; \
    /endif%; \
  /done

/def -i ~gtf_attach_kb_bash = \
  /(gtf_keyset := map_new( \
    "^B","/dokey_left", "^F","/dokey_right", "^P","/dokey_recallb", "^N","/dokey_recallf", \
    "^G","/@beep 1", "^L","/dokey_redraw", "^Q","/dokey_lnext", "^V","/dokey_lnext", "^S","/dokey_pause", \
    "^T","/kb_transpose_chars", "^X^R","/load ~/.tfrc", "^X^V","/@version", "^X^?","/kb_backward_kill_line", \
    "^[^E","/kb_expand_line", "^[ ","/kb_collapse_space", "^[=","/kb_goto_match", \
    "^[.","/kb_last_argument", "^[_","/kb_last_argument", "^[<","/dokey_recallbeg", "^[>","/dokey_recallend", \
    "^[c","/kb_capitalize_word", "^[l","/kb_downcase_word", "^[u","/kb_upcase_word", "^[d","/kb_kill_word", \
    "^[n","/dokey_searchf", "^[p","/dokey_searchb"))%; \
  /~gtf_keyset
/~gtf_on_keyboard ~gtf_attach_kb_bash

;; Bound already? Then over again, so that /defaultkeys off takes these too.
/if (gtf_keys_level !~ "") \
  /~gtf_unbind_keys%; \
  /set gtf_rekeying=1%; \
  /gtf_bind_keys%; \
  /unset gtf_rekeying%; \
/endif
