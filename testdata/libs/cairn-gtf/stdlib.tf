;;; stdlib.tf: the TF standard library for gtfparser2.
;;; Specified in docs/specification/library.
;;; The host puts this folder in the engine's library directories and loads
;;; this file before user configuration.
;;; Loaded with -lib, the helpers are hidden from the lanes below the library;
;;; a host sets gtf_private=0 before loading to leave them visible.
;;;
;;; What a host supplies, module by module, and what happens without it.
;;; (features() answers only for the engine's feature names; the rest cannot
;;; be tested from a script yet.)
;;;   all          output, send          required
;;;   worlds       world registry, connect, /fg, hooks WORLD CONNECT LOGIN
;;;                PROMPT PROXY CONFAIL  no login, going or retry
;;;   defs         /limit                "LIMIT ON" never shown
;;;   tfstatus     status line drawing   layout kept, nothing drawn
;;;   kbfunc       input line            editing does nothing
;;;   kbbind       keycode()             only the xterm sequences are bound
;;;   complete     input line; shell     no completion; no file names (off until
;;;                                      /completions on; not on web or mobile)
;;;   io           shell ("process")     /psh unavailable
;;;   watch, quoter (/qmud)  captures    "% qmud: ..."; watch never reports
;;;   quoter (/qsh) shell ("process")    not defined; nor on web or mobile
;;;   qmac         -                     not defined on web or mobile
;;;   world-q      BGTEXT, moresize()    queue stays empty
;;;   interop      lua and js runtimes   the call reports an error
;;;   charset /charset_menu        menus are left to the person
;;; It is complete on its own. charset.tf and the other files named in
;;; its specs are loaded by name. An application's own library loads this one
;;; first, then its own files.
;;; /load -s

/set tf_stdlib_id=gtflib 0.2

/load -o -q -s base.tf
/load -o -q -s autoload.tf
;; The keys bound before the library stay theirs.
/def -i ~gtf_first_keys = \
  /let _taken=%; \
  /let _heads=%; \
  /~gtf_scan_keys%; \
  /(gtf_first_taken := _taken, gtf_first_heads := _heads)%; \
  /set gtf_first=1
/~gtf_first_keys
/undef ~gtf_first_keys
;;; Loaded on first use (autoload.tf). This is the whole table. Nothing here
;;; sets a hook, a binding, a trigger or a variable that start-up needs.
;; Before the person's own files: a name already a macro stays theirs.
/autoload lisp.tf car cadr caddr cdr cddr cdddr length reverse unique remove mapcar maplist
/autoload textencode.tf textencode textdecode
/autoload stack-q.tf push enqueue pop dequeue
/autoload at.tf at
/autoload tools.tf edmac reedit getline edvar edworld name
/autoload quoter.tf qdef _qdef qworld qfile qtf qmud
/if (features("process") & !gtf__handheld()) /autoload quoter.tf qsh%; /endif
/if (!gtf__handheld()) /autoload qmac.tf qmac%; /endif
/autoload watch.tf watch unwatch _watch
/autoload alias.tf alias unalias purgealias ~listalias
/autoload map.tf mark map path unpath unmark revert _revert_aux savepath dopath _map_send
/autoload spedwalk.tf speedwalk
/autoload tr.tf tr
/autoload relog.tf relog
/autoload filexfer.tf getfile putfile getfile_MUCK getfile_UNIX getfile_LP putfile_MUCK putfile_UNIX putfile_LP
;; The editing commands the keys run, loaded at the first one. The keys are
;; bound below, or when a keyboard is attached; scripts may call these without.
/autoload kbfunc.tf kb_tab dokey_bspc dokey_dch dokey_bword dokey_dword dokey_deol dokey_dline dokey_home \
  dokey_end dokey_left dokey_right dokey_wleft dokey_wright dokey_up dokey_down dokey_page dokey_pageback \
  dokey_pgdn dokey_pgup dokey_hpage dokey_hpageback dokey_line dokey_lineback dokey_socketf dokey_socketb \
  dokey_lnext dokey_newline dokey_pause dokey_recallb dokey_recallbeg dokey_recallend dokey_recallf \
  dokey_redraw dokey_searchb dokey_searchf dokey_flush dokey_selflush
/autoload kbfunc.tf kb_backward_kill_line kb_nth_word kb_kill_word kb_backward_kill_word kb_capitalize_word \
  kb_upcase_word kb_downcase_word kb_transpose_chars kb_last_argument kb_expand_line kb_goto_match \
  kb_collapse_space kb_toggle_limit kb_up_or_recallb kb_down_or_recallf kb_world
;; Completion is off until /completions on. Web and mobile have none.
/autoload completions.tf completions complete key_esc_tab
/if (!gtf__handheld()) \
  /autoload complete.tf ~gtf_complete common_prefix _complete_from_list complete_user_defined \
    complete_input_history complete_dynamic complete_worldname complete_sockname complete_macroname \
    complete_variable complete_filename complete_hostname complete_context%; \
/endif
/load -o -q -s io.tf
/load -o -q -s worlds.tf
/load -o -q -s defs.tf
/load -o -q -s tfstatus.tf
/load -o -q -s kbbind.tf
/load -o -q -s world-q.tf
;; The commands tf offers without being asked. grep.tf, textutil.tf (whose
;; filters take the same names), tintin.tf and the keys of kbregion.tf are
;; loaded by name.
;; Its defaults, tick_warn and tick_action, are there from the start.
/load -o -q -s tick.tf
/if (gtf_autoload =~ "0") /~gtf_autoload_all%; /endif
/unset gtf_first
/unset gtf_first_taken
/unset gtf_first_heads

;;; /load -s end
;; The site file, after the base; a missing one is silent (BAS-05).
/def -i ~gtf_site = \
  /try%; \
    /load -q %{TFLIBDIR}/local.tf%; \
  /catch _error%; \
    /if (map_get(_error, "kind") !~ "load") /echo -e %% local.tf: $[map_get(_error, "message")]%; /endif%; \
  /endtry
/~gtf_site
/undef ~gtf_site
