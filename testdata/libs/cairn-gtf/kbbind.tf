;;; kbbind: the key layer and the default bindings (spec 20-keys).
;;; A sequence runs /key_<name>, and ESC before it runs /key_esc_<name>. The
;;; tables below are the whole layout. tf's own bindings are in kb-tf.tf.
;;; /load -s

/load -o -q base.tf

;; /~keyname <KeyName>: the terminal's own sequence for the key, if it has one.
;; It takes the place of the table's entry, but not of an earlier binding. A
;; host may give the raw bytes: written as the table writes them, so that /purge,
;; which compares text, finds the entry it replaces. An application with no
;; keyboard seam has no sequences to give, and nothing is asked of it.
/def -i ~keyname = \
  /if (seam("terminal.keycode") =~ "absent") /return%; /endif%; \
  /let _seq=$[gtf__keys(keycode({1}))]%; \
  /if (_seq !~ "" & !gtf__taken(_seq)) \
    /@purge -i -msimple -b"%{_seq}"%; \
    /~gtf_bind %{_seq} /key_$[tolower({1})]%; \
  /endif

;; The named keys with a default: their sequences, under the name as after
;; "key_". ^[ before a sequence, what some terminals send for Alt, is "esc_".
;; Every other named key runs its key_ macro too, once someone has defined it
;; (bind_keynames()), with no binding of its own. With _client set, only the
;; function and paging keys and those that change world are bound.
/def -i ~gtf_keyseqs = \
  /let _keys=%; \
  /if (_client) \
    /(_keys := map_new( \
      "f1","^[[11~ ^[OP ^[[224z", "pgup","^[[5~", "pgdn","^[[6~", "ctrl_pgup","^[[5;5~", "ctrl_pgdn","^[[6;5~", \
      "meta_up","^[[1;3A", "meta_down","^[[1;3B", "esc_up","^[^[[A ^[^[OA", "esc_down","^[^[[B ^[^[OB"))%; \
  /else \
    /(_keys := map_new( \
      "tab","^I", "insert","^[[2~ ^[[L", "delete","^[[3~", "home","^[[1~ ^[OH ^[[H", "end","^[[4~ ^[OF ^[[F", \
      "pgup","^[[5~", "pgdn","^[[6~", "up","^[[A ^[OA", "down","^[[B ^[OB", "right","^[[C ^[OC", "left","^[[D ^[OD", \
      "ctrl_up","^[[1;5A", "ctrl_down","^[[1;5B", "ctrl_right","^[[1;5C", "ctrl_left","^[[1;5D", \
      "ctrl_home","^[[1;5~ ^[[1;5H", "ctrl_end","^[[4;5~ ^[[1;5F", "ctrl_delete","^[[3;5~", \
      "ctrl_pgup","^[[5;5~", "ctrl_pgdn","^[[6;5~", "f1","^[[11~ ^[OP ^[[224z", \
      "meta_up","^[[1;3A", "meta_down","^[[1;3B", "meta_right","^[[1;3C", "meta_left","^[[1;3D", \
      "meta_delete","^[[3;3~", "esc_up","^[^[[A ^[^[OA", "esc_down","^[^[[B ^[^[OB", \
      "esc_right","^[^[[C ^[^[OC", "esc_left","^[^[[D ^[^[OD", "esc_delete","^[^[[3~"))%; \
  /endif%; \
  /let _taken=%; \
  /let _heads=%; \
  /~gtf_scan_keys%; \
  /let _any=$[set_len(_taken)]%; \
  /let _bound=%; \
  /foreach _key,_list in _keys%; \
    /let _bound=%{_bound} %{_key}%; \
    /foreach _seq in words(_list)%; \
      /if (!_any | !gtf__taken(_seq)) /(bind_unbound(_seq, strcat("/key_", _key)))%; /endif%; \
    /done%; \
  /done%; \
  /(bind_keynames(_client ? 2 : 1, _bound))%; \
  /let _names=PgDn PgUp F1%; \
  /if (!_client) /let _names=Up Down Right Left Insert Delete Home %{_names}%; /endif%; \
  /foreach _name in words(_names)%; \
    /~keyname %{_name}%; \
  /done
;; What the named keys do until a user redefines them. Meta is what the
;; xterm-style Alt sequences are called; ESC before the key, "esc_".
/def -i ~gtf_keys = \
  /(gtf_key_defaults := map_new( \
    "up","/kb_up_or_recallb", "down","/kb_down_or_recallf", "left","/dokey_left", "right","/dokey_right", \
    "ctrl_up","/dokey_recallb", "ctrl_down","/dokey_recallf", "ctrl_left","/dokey_wleft", "ctrl_right","/dokey_wright", \
    "ctrl_home","/dokey_recallbeg", "ctrl_end","/dokey_recallend", "ctrl_delete","/kb_kill_word", \
    "ctrl_pgup","/dokey_socketb", "ctrl_pgdn","/dokey_socketf", \
    "home","/dokey_home", "end","/dokey_end", "pgup","/dokey_pageback", "pgdn","/dokey_page", "tab","/kb_tab", \
    "insert","/@test insert := !insert", "delete","/dokey_dch", "bspc","/dokey_bspc", "f1","/help", \
    "esc_left","/dokey_wleft", "esc_right","/dokey_wright", "esc_delete","/kb_kill_word", \
    "esc_up","/dokey_socketb", "esc_down","/dokey_socketf", "meta_left","/key_esc_left", "meta_right","/key_esc_right", \
    "meta_up","/key_esc_up", "meta_down","/key_esc_down", "meta_delete","/key_esc_delete"))%; \
  /foreach _key,_command in gtf_key_defaults%; \
    /if (!gtf__defined(strcat("key_", _key))) /def -i key_%{_key} = %{_command}%; /endif%; \
  /done
/~gtf_keys
/undef ~gtf_keys

;; Bindings that are not named keys. keyboard_style uses this map to take
;; some away and put them back. ^[b and ^[f are what Option with Left and
;; Right sends on some terminals. The other ESC keys are tf's, all but the
;; count keys (ESC digits and ESC -), since ESC 1-9 choose a world here.
/def -i ~gtf_bindings = \
  /(gtf_bindings := map_new( \
    "^A","/dokey_home", "^D","/dokey_dch", "^E","/dokey_end", "^K","/dokey_deol", "^L","/dokey_redraw", \
    "^R","/dokey_searchb", "^U","/kb_backward_kill_line", \
    "^[^H","/kb_backward_kill_word", "^[^?","/kb_backward_kill_word", \
    "^[b","/key_meta_left", "^[f","/key_meta_right", \
    "^[^E","/kb_expand_line", "^[^L","/@dokey clear", "^[^N","/dokey_line", "^[^P","/dokey_lineback", \
    "^[ ","/kb_collapse_space", "^[=","/kb_goto_match", "^[.","/kb_last_argument", "^[_","/kb_last_argument", \
    "^[<","/dokey_recallbeg", "^[>","/dokey_recallend", "^[J","/dokey_selflush", "^[L","/kb_toggle_limit", \
    "^[c","/kb_capitalize_word", "^[l","/kb_downcase_word", "^[u","/kb_upcase_word", "^[d","/kb_kill_word", \
    "^[h","/dokey_hpage", "^[j","/dokey_flush", "^[n","/dokey_searchf", "^[p","/dokey_searchb", \
    "^[v","/@test insert := !insert", "^[{","/dokey_socketb", "^[}","/dokey_socketf", \
    "^[w","/to_active_or_prev_world", "^[;","/complete user_defined", "^[i","/complete input_history", \
    "^[/","/complete filename", "^[@","/complete hostname", "^[%%","/complete variable", \
    "^[$$","/complete macroname", "^[^W","/complete worldname"))%; \
  /for_range _digit 1 9 /(map_set(gtf_bindings, strcat("^[", _digit), strcat("/kb_world ", _digit)))

;; The bindings themselves, which wait for a keyboard. ^W goes only where
;; nothing, such as the terminal's own settings, is bound. A host that edits its
;; own line gets the keys that leave it alone: function and paging keys,
;; scrolling and switching worlds.
/def -i ~gtf_attach_kbbind = \
  /let _client=$[gtf__keylevel() =~ "client"]%; \
  /~gtf_keyseqs%; \
  /let _taken=%; \
  /let _heads=%; \
  /~gtf_scan_keys%; \
  /let _any=$[set_len(_taken)]%; \
  /~gtf_bindings%; \
  /let _ours=%; \
  /(_ours := set_from(words("^[{ ^[} ^[J ^[L ^[h ^[j ^[w ^[^L ^[^N ^[^P")))%; \
  /foreach _seq,_command in gtf_bindings%; \
    /if ((!_client | set_has(_ours, _seq) | regmatch("^/kb_world ", _command)) & (!_any | !gtf__taken(_seq))) /(bind_unbound(_seq, _command))%; /endif%; \
  /done%; \
  /if (_client) /return 1%; /endif%; \
  /~bind_if_not_bound ^W /dokey_bword
/~gtf_on_keyboard ~gtf_attach_kbbind

;; The library's editing functions are called by the keys' macros; redefining
;; one is usually a mistake.
/def -i -F -h'REDEF macro {dokey_*|kb_*}*' ~hook_redef_dokey = \
  /if (!gtf_kb_loading) \
    /echo -e %% Warning: redefining the %{2} macro is not recommended; instead, you should probably redefine the /key_* macro that calls it.  See /help keys.%; \
  /endif

/def -i -F -h'NOMACRO key_*' no_named_key_macro = \
  /let _key=$[substr({1}, 4)]%; \
  /echo -e -p %% The key "@{B}%{_key}@{n}" is undefined; you may use "/def key_%{_key} = <commands>" to define it.  See "/help keys".
