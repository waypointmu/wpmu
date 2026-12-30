;;; Panel keys for the terminal front end (spec 52-cairn-keys, CKY-0x).
;;; /load -s

/load -o -q base.tf

;; /~cairn_panel_key <sequence> <command>: the panel keys win over an earlier
;; binding of the same keys. Where either sequence only begins the other, the
;; earlier one stays. Both without a word.
/def -i ~cairn_panel_key = \
  /if (!gtf_rekeying) /@purge -i -msimple -b"%{1}"%; /endif%; \
  /try%; \
    /def -i -b'%{1}' = %{-1}%; \
  /catch%; \
  /endtry

/def -i ~cairn_panel_keys = \
  /foreach _seq,_action in map_new( \
    "^Xn","next", "^O","next", "^Xo","next", "^Xp","prev", "^XO","prev", "^Xx","world", "^X^X","world", \
    "^X0","close", "^X/","numbers", "^X?","numbers", "^Xf","focus toggle", "^Xz","zoom", "^Xw","mode", \
    "^Xm","menu", "^Xt","tab next", "^XT","tab prev", "^Xa","attention", "^X-","resize -4", \
    "^X+","resize +4", "^X=","resize +4")%; \
    /~cairn_panel_key %{_seq} /winnav %{_action}%; \
  /done%; \
  /foreach _arrow,_direction in map_new("A","up", "B","down", "C","right", "D","left")%; \
    /~cairn_panel_key ^X^[[%{_arrow} /winnav %{_direction}%; \
    /~cairn_panel_key ^X^[O%{_arrow} /winnav %{_direction}%; \
  /done%; \
  /for_range _n 1 9 /~cairn_panel_key ^X%%{_n} /winnav goto %%{_n}

/def -i ~gtf_attach_cairn_kbbind = \
  /~cairn_panel_keys%; \
  /~cairn_panel_key ^Xe /emoji pick
/~gtf_on_keyboard ~gtf_attach_cairn_kbbind
;; Bound with the others when a keyboard comes; the style goes last.
/test gtf_key_parts := strcat(replace(" cairn_kbbind", "", gtf_key_parts), " cairn_kbbind")
