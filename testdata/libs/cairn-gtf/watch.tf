;;; watch: tell when a player connects (spec 41, TOL-3x).
;;; The names are a set. Each poll captures the WHO reply, unseen, and matches
;;; its lines against a pattern set of the names.
;;; Needs a host that performs captures, and send and lines.
;;; /load -s

/load -o -q base.tf
/load -o -q io.tf

/def -i gtf__watched = /return gtf_watched =~ "" ? (gtf_watched := set_new()) : gtf_watched

/def -i watch = \
  /(gtf__watched())%; \
  /if (!{#}) \
    /if (!set_len(gtf_watched)) \
      /echo -e %% You are watching for: %{gtf_watch_none}%; \
    /else \
      /echo -e %% You are watching for: $[list_join(list_reverse(set_items(gtf_watched)), "|")]|%; \
    /endif%; \
    /return 1%; \
  /endif%; \
  /let _name=$[tolower({1})]%; \
  /if (set_has(gtf_watched, _name)) \
    /echo -e %% You are already watching for that person!%; \
    /return 0%; \
  /endif%; \
  /(set_add(gtf_watched, _name))%; \
  /~gtf_watch_later

/def -i unwatch = \
  /(gtf__watched())%; \
  /if (!{#}) \
    /echo -e %% Use /unwatch <name> or /unwatch -a for all.%; \
    /return 0%; \
  /endif%; \
  /if ({1} =~ "-a") \
    /(gtf_watched := set_new())%; \
    /set gtf_watch_none=|%; \
    /return 1%; \
  /endif%; \
  /if (!set_del(gtf_watched, tolower({1}))) \
    /echo -e %% You already weren't watching for that person!%; \
    /return 0%; \
  /endif

;; One poll is pending at most.
/def -i ~gtf_watch_later = \
  /(gtf__watched())%; \
  /if (!gtf_watch_waiting & set_len(gtf_watched)) \
    /set gtf_watch_waiting=1%; \
    /repeat -60 1 /_watch%; \
  /endif

;; One poll now.
/def -i _watch = \
  /(gtf__watched())%; \
  /if (!set_len(gtf_watched)) /set gtf_watch_waiting=0%; /return 1%; /endif%; \
  /set gtf_watch_waiting=1%; \
  /async ~gtf_watch_reply op_capture("WHO")

;; The first word of a line, whole, against each name.
/def -i ~gtf_watch_reply = \
  /(gtf__watched())%; \
  /set gtf_watch_waiting=0%; \
  /if ({1}) \
    /let _names=%; \
    /(_names := patset_new("regexp"))%; \
    /foreach _name in gtf_watched%; \
      /let _literal=$[escape(".\\^$$*+?()[]{}|", _name)]%; \
      /(patset_add(_names, _name, strcat("(?i)^", _literal, "(?![\\p{L}\\p{N}_])")))%; \
    /done%; \
    /let _reply=%; \
    /(_reply := event_data())%; \
    /foreach _line in map_get(_reply, "result")%; \
      /foreach _name in patset_match(_names, _line)%; \
        /if (set_del(gtf_watched, _name)) /echo - # %{_name} has connected.%; /endif%; \
      /done%; \
    /done%; \
  /endif%; \
  /~gtf_watch_later
