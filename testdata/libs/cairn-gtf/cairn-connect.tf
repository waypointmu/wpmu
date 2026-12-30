;;; cairn-connect: WaypointMU's loading and connecting commands (spec 50,
;;; BOOT-20 to 24). A WaypointMU client loads it; its /connect
;;; must take -L and -r for /lconnect and /rconnect to work.
;;; /load -s

/load -o -q base.tf
/load -o -q worlds.tf

/def -i lconnect = /connect -L %*
/def -i rconnect = /connect -r %*

;; /~cairn_spaced <words...> sets the caller's _args: the words, with a saved
;; world's name typed with spaces or "'" joined up. Leading options stay; a
;; "<host> <number>" is not a name. After -r the first word may be a relay.
/def -i ~cairn_spaced = \
  /(_args := {*})%; \
  /let _words=%; \
  /let _lead=%; \
  /let _relay=0%; \
  /(_words := words({*}), _lead := list_new())%; \
  /while (list_len(_words) & substr(list_get(_words, 0), 0, 1) =~ "-") \
    /if (strncmp(list_get(_words, 0), "-r", 2) == 0) /(_relay := 1)%; /endif%; \
    /(list_push(_lead, list_get(_words, 0)), _words := list_slice(_words, 1, list_len(_words)))%; \
  /done%; \
  /let _found=%; \
  /~cairn_spaced_name%; \
  /if (_found =~ "" & _relay & list_len(_words) > 1) \
    /(list_push(_lead, list_get(_words, 0)), _words := list_slice(_words, 1, list_len(_words)))%; \
    /~cairn_spaced_name%; \
  /endif%; \
  /if (_found !~ "") \
    /(list_push(_lead, _found), _args := list_join(_lead, " "))%; \
  /endif

;; The caller's _found: the world the caller's _words name together, as the
;; engine looks names up, written without spaces.
/def -i ~cairn_spaced_name = \
  /if (!list_len(_words) | \
      (list_len(_words) == 2 & regmatch("^[0-9]+$$", list_get(_words, 1)))) \
    /return 0%; \
  /endif%; \
  /(_found := replace(" ", "_", world_info(list_join(_words, " "), "name")))

;; These replace the built-in /connect and the library's /world. That is meant,
;; so no warning is shown for it.
/def -i -ag -h'CONFLICT' ~cairn_quiet_conflict
/def -i -ag -h'REDEF' ~cairn_quiet_redef
/def -i connect = \
  /let _args=%; \
  /~cairn_spaced %*%; \
  /@connect %{_args}
/def -i world = \
  /let _args=%; \
  /~cairn_spaced %*%; \
  /~gtf_world %{_args}
/undef ~cairn_quiet_conflict
/undef ~cairn_quiet_redef
