;;; cairn-worlds: WaypointMU's world windows (spec 50, BOOT-30 to BOOT-32).
;;; A client with windows (%gtf_dialogs) supplies wpmu_dialog(name), which
;;; opens one and returns 0 if it cannot. Without windows, /addworld and
;;; /listworlds are left alone, as is a command the person has defined.
;;; A command whose output is captured, as by $(), is left alone too.
;;; /load -s

/load -o -q worlds.tf

;; The window <name>: 0 when there is none to open.
/def -i cairn__window = /return gtf__function("wpmu_dialog") ? wpmu_dialog({1}) : 0

;; The two commands are each one macro, so that wpmu_typed() (the client's own,
;; where it has one) sees the line the person typed, and so does the client's
;; /addworld when it is given arguments.
;; -g asks for the world manager, and so does the bare command typed in the GUI.
/def -i ~cairn_windows = \
  /if (gtf_dialogs =~ "" | gtf_dialogs =~ "0") /return 0%; /endif%; \
  /def -i -ag -h'CONFLICT' ~cairn_quiet_conflict%; \
  /def -i -ag -h'REDEF' ~cairn_quiet_redef%; \
  /if (!gtf__theirs("addworld")) \
    /def -i addworld = \
      /if (!{#} & (gtf__function("wpmu_typed") ? wpmu_typed() : typed())) \
        /if (cairn__window("worlds-add")) /return 1%%; /endif%%; \
      /endif%%; \
      /@addworld %%*%; \
  /endif%; \
  /if (!gtf__theirs("listworlds")) \
    /def -i listworlds = \
      /let _asked=$$[regmatch("(^| )-g( |$$$$)", {*})]%%; \
      /if (_asked | (!{#} & gtf_front =~ "gui" & (gtf__function("wpmu_typed") ? wpmu_typed() : typed()) & !output_captured())) \
        /let _status=$$[cairn__window("worlds")]%%; \
        /if (_status | _asked) /return _status%%; /endif%%; \
      /endif%%; \
      /@listworlds %%*%; \
  /endif%; \
  /@undef ~cairn_quiet_conflict%; \
  /@undef ~cairn_quiet_redef
/~cairn_windows
/undef ~cairn_windows
