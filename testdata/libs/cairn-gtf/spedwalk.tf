;;; spedwalk: "3n2e" walks five rooms (spec 42, MOV-1x).
;;; It is on while the hook ~speedwalk exists.
;;; /load -s

/load -o -q base.tf

/def -i speedwalk = \
  /if (gtf__defined("~speedwalk")) \
    /@purge -i -msimple ~speedwalk%; \
    /echo -e %% Speedwalk disabled.%; \
  /else \
    /def -i -pmaxpri -mregexp -h'SEND ^([0-9]*[nsewud])+$$' ~speedwalk = /~do_speedwalk %%*%; \
    /echo -e %% Speedwalk enabled.%; \
  /endif

/def -i ~do_speedwalk = \
  /let _left=%{*}%; \
  /let _times=0%; \
  /let _step=%; \
  /while (regmatch("^([0-9]*)([nsewud])", _left)) \
    /(_times := {P1} =~ "" ? 1 : {P1} + 0, _step := {P2}, _left := {PR})%; \
    /while (_times > 0) \
      /~do_speedwalk_aux %{_step}%; \
      /(--_times)%; \
    /done%; \
  /done

;; One move. A map being made listens for the event.
/def -i ~do_speedwalk_aux = \
  /(send({1}))%; \
  /emit gtf_move %{1}
