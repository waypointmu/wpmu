;;; kb-tf: tf's own key bindings, in place of the library's (spec 20-keys,
;;; SKY-7x). Not loaded unless asked for:  /require kb-tf.tf
;;; Bindings and key_ macros of your own stay.
;;; /load -s

/load -o -q base.tf
/load -o -q kbbind.tf
/load -o -q world-q.tf

;; Sequences by key name, and the modified forms built from them. With
;; _client set, only the function and paging keys are bound.
/def -i ~gtf_keyseqs = \
  /let _keys=%; \
  /(_keys := map_new( \
    "tab","^I", "shift_tab","^[[Z", \
    "insert","^[[2~ ^[[L", "delete","^[[3~", "home","^[[1~ ^[OH ^[[H", "end","^[[4~ ^[OF ^[[F", \
    "pgup","^[[5~", "pgdn","^[[6~", \
    "nkpTab","^[OI", "nkpEnt","^[OM", "nkp*","^[Oj", "nkp+","^[Ok", "nkp,","^[Ol", "nkp-","^[Om", \
    "nkp.","^[On", "nkp/","^[Oo", "nkp=","^[OX"))%; \
  /foreach _letter,_arrow in map_new("A","up", "B","down", "C","right", "D","left", "E","center")%; \
    /(map_set(_keys, _arrow, strcat("^[[", _letter, " ^[O", _letter)))%; \
  /done%; \
  /foreach _mod,_name in map_new("5","ctrl_", "3","meta_", "2","shift_")%; \
    /foreach _letter,_arrow in map_new("A","up", "B","down", "C","right", "D","left")%; \
      /(map_set(_keys, strcat(_name, _arrow), strcat("^[[1;", _mod, _letter)))%; \
    /done%; \
    /foreach _key,_code in map_new("insert",2, "delete",3, "pgup",5, "pgdn",6)%; \
      /(map_set(_keys, strcat(_name, _key), strcat("^[[", _code, ";", _mod, "~")))%; \
    /done%; \
    /(map_set(_keys, strcat(_name, "home"), strcat("^[[1;", _mod, "~ ^[[1;", _mod, "H")), \
      map_set(_keys, strcat(_name, "end"), strcat("^[[4;", _mod, "~ ^[[1;", _mod, "F")))%; \
  /done%; \
  /for_range _digit 0 9 /(map_set(_keys, strcat("nkp", _digit), strcat("^[O", substr("pqrstuvwxy", _digit, 1))))%; \
  /let _f=0%; \
  /let _seqs=%; \
  /foreach _code in words("11 12 13 14 15 17 18 19 20 21 23 24 25 26 28 29 31 32 33 34")%; \
    /(++_f, _seqs := strcat("^[[", _code, "~"))%; \
    /if (_f <= 4) /(_seqs := strcat(_seqs, " ^[O", substr("PQRS", _f - 1, 1)))%; /endif%; \
    /if (_f <= 10) /(_seqs := strcat(_seqs, " ^[[", 223 + _f, "z"))%; \
    /elseif (_f <= 12) /(_seqs := strcat(_seqs, " ^[[", 181 + _f, "z"))%; \
    /endif%; \
    /(map_set(_keys, strcat("f", _f), _seqs))%; \
    /foreach _mod,_name in map_new("5","ctrl_", "3","meta_", "2","shift_")%; \
      /(_seqs := strcat("^[[", _code, ";", _mod, "~"))%; \
      /if (_f <= 4) /(_seqs := strcat(_seqs, " ^[O", _mod, substr("PQRS", _f - 1, 1)))%; /endif%; \
      /(map_set(_keys, strcat(_name, "f", _f), _seqs))%; \
    /done%; \
  /done%; \
  /let _taken=%; \
  /let _heads=%; \
  /~gtf_scan_keys%; \
  /let _any=$[set_len(_taken)]%; \
  /foreach _key,_list in _keys%; \
    /if (!_client | regmatch("^(ctrl_|meta_|shift_)?(f[0-9]+|pgup|pgdn)$$", _key)) \
      /foreach _seq in words(_list)%; \
        /if (!_any | !gtf__taken(_seq)) /(bind_unbound(_seq, strcat("/key_", _key)))%; /endif%; \
        /let _esc=^[%{_seq}%; \
        /if (!_any | !gtf__taken(_esc)) /(bind_unbound(_esc, strcat("/key_esc_", _key)))%; /endif%; \
      /done%; \
    /endif%; \
  /done%; \
  /let _names=PgDn PgUp F1 F2 F3 F4 F5 F6 F7 F8 F9 F10 F11 F12 F13 F14 F15 F16 F17 F18 F19%; \
  /if (!_client) /let _names=Up Down Right Left Insert Delete Home %{_names}%; /endif%; \
  /foreach _name in words(_names)%; \
    /~keyname %{_name}%; \
  /done
;; The bindings that are not named keys.
/def -i ~gtf_bindings = \
  /(gtf_bindings := map_new( \
    "^A","/dokey_home", "^B","/dokey_left", "^D","/dokey_dch", "^E","/dokey_end", "^F","/dokey_right", \
    "^G","/@beep 1", "^K","/dokey_deol", "^L","/dokey_redraw", "^N","/dokey_recallf", "^P","/dokey_recallb", \
    "^Q","/dokey_lnext", "^S","/dokey_pause", "^T","/kb_transpose_chars", "^U","/kb_backward_kill_line", \
    "^X^R","/load ~/.tfrc", "^X^V","/@version", "^X^?","/kb_backward_kill_line", \
    "^X[","/dokey_hpageback", "^X]","/dokey_hpage", "^X{","/dokey_pageback", "^X}","/dokey_page", \
    "^[^E","/kb_expand_line", "^[^H","/kb_backward_kill_word", "^[^?","/kb_backward_kill_word", \
    "^[^L","/@dokey clear", "^[^N","/dokey_line", "^[^P","/dokey_lineback", "^[ ","/kb_collapse_space", \
    "^[=","/kb_goto_match", "^[.","/kb_last_argument", "^[_","/kb_last_argument", \
    "^[<","/dokey_recallbeg", "^[>","/dokey_recallend", "^[J","/dokey_selflush", "^[L","/kb_toggle_limit", \
    "^[b","/dokey_wleft", "^[f","/dokey_wright", "^[c","/kb_capitalize_word", "^[l","/kb_downcase_word", \
    "^[u","/kb_upcase_word", "^[d","/kb_kill_word", "^[h","/dokey_hpage", "^[j","/dokey_flush", \
    "^[n","/dokey_searchf", "^[p","/dokey_searchb", "^[v","/@test insert := !insert", "^]","/bg", \
    "^[{","/dokey_socketb", "^[}","/dokey_socketf", "^[-","/set kbnum=-", "^[0","/set kbnum=+"))%; \
  /for_range _digit 1 9 /(map_set(gtf_bindings, strcat("^[", _digit), strcat("/set kbnum=+", _digit)))

;; The bindings themselves, which wait for a keyboard. The last three go only
;; where nothing, such as the terminal's own settings, is bound. A host that
;; edits its own line gets the keys that leave it alone: function and paging
;; keys, scrollback and switching worlds.
/def -i ~gtf_attach_kbbind = \
  /let _client=$[gtf__keylevel() =~ "client"]%; \
  /~gtf_keyseqs%; \
  /let _taken=%; \
  /let _heads=%; \
  /~gtf_scan_keys%; \
  /let _any=$[set_len(_taken)]%; \
  /~gtf_bindings%; \
  /let _ours=%; \
  /(_ours := set_from(words("^] ^[{ ^[} ^[J ^[L ^[h ^[j ^[^L ^[^N ^[^P")))%; \
  /foreach _seq,_command in gtf_bindings%; \
    /if ((!_client | set_has(_ours, _seq)) & (!_any | !gtf__taken(_seq))) /(bind_unbound(_seq, _command))%; /endif%; \
  /done%; \
  /~bind_if_not_bound ^[w /to_active_or_prev_world%; \
  /if (_client) /return 1%; /endif%; \
  /~bind_if_not_bound ^R /@dokey refresh%; \
  /~bind_if_not_bound ^V /dokey_lnext%; \
  /~bind_if_not_bound ^W /dokey_bword%; \
  /foreach _seq,_kind in map_new("^[;","user_defined", "^[i","input_history", "^[/","filename", \
      "^[@","hostname", "^[%","variable", "^[$","macroname", "^[^W","worldname")%; \
    /~bind_if_not_bound %{_seq} /complete %{_kind}%; \
  /done


;; What tf's named keys run, in place of the library's own. A key_ macro the
;; person has defined stays.
/def -i ~gtf_tf_keys = \
  /let _tf=%; \
  /(_tf := map_new( \
    "ctrl_pgdn","/dokey_flush", "esc_left","/dokey_socketb", "esc_right","/dokey_socketf", \
    "esc_delete","/kb_backward_kill_word", "ctrl_delete","", "ctrl_pgup","", "esc_up","", "esc_down","", \
    "meta_up","/key_esc_up", "meta_down","/key_esc_down"))%; \
  /foreach _key in words("insert delete home end pgup pgdn up down left right f1 f2 f3 f4 f5 f6 f7 f8 f9 f10 f11 f12")%; \
    /(map_set(_tf, strcat("meta_", _key), strcat("/key_esc_", _key)))%; \
  /done%; \
  /foreach _key,_command in _tf%; \
    /let _name=key_%{_key}%; \
    /let _ours=$[map_get(gtf_key_defaults, _key, "")]%; \
    /let _body=%; \
    /if (gtf__defined(_name)) /(_body := map_get(list_get(macro_query(map_new("name", _name)), 0), "body"))%; /endif%; \
    /if (_body =~ "" | _body =~ _ours) \
      /if (_body !~ "") /@undef %{_name}%; /endif%; \
      /if (_command !~ "") /def -i %{_name} = %{_command}%; /endif%; \
    /endif%; \
  /done

;; Bound now? Then over again, as tf has them.
/~gtf_tf_keys
/if (gtf_keys_level !~ "") \
  /~gtf_unbind_keys%; \
  /set gtf_rekeying=1%; \
  /gtf_bind_keys%; \
  /unset gtf_rekeying%; \
/endif
