;;; world-q: queue of worlds with unseen lines (spec 31, ACT-1x).
;;; The queues are words in variables, combined as sets.
;;; /load -s

/load -o -q base.tf
;; Its commands are used only when a key or command asks for a world.
/if (!gtf__defined("dequeue")) /load -o -q stack-q.tf%; /endif

;; Is a word in a text of blank-separated words.
/def -i gtf__queued = /return strstr(strcat(" ", {1}, " "), strcat(" ", {2}, " ")) >= 0

;; The words of a text without one of them.
/def -i gtf__without = /return list_join(set_items(set_diff(set_from(words({2})), set_new({1}))), " ")

/def -i -F -pmaxpri -h'BGTEXT' activity_queue_hook = \
  /if ({1} !~ "rwho" & !gtf__queued(active_worlds, {1})) \
    /set active_worlds=%{active_worlds} %{1}%; \
  /endif

;; fg_world remembers the world being left.
/def -i -F -pmaxpri -h'WORLD' prev_world_hook = \
  /let _left=%{fg_world}%; \
  /let _entered=%1%; \
  /set active_worlds=$[gtf__without(_entered, active_worlds)]%; \
  /if (_left !~ "" & _left !~ "rwho" & _left !~ _entered) \
    /if (moresize("", _left) > 0) \
      /if (!gtf__queued(active_worlds, _left)) /set active_worlds=%{active_worlds} %{_left}%; /endif%; \
    /else \
      /set prev_worlds=%{_left} $[gtf__without(_left, prev_worlds)]%; \
    /endif%; \
  /endif%; \
  /set fg_world=%{_entered}

/def -i list_active_worlds = \
  /if (active_worlds =~ "") /echo -e %% No active worlds.%; \
  /else /echo -e %% Active worlds:  %{active_worlds}%; \
  /endif

/def -i to_active_world = \
  /let _next=$(/dequeue active_worlds)%; \
  /if (_next !~ "") /@fg %{_next}%; \
  /else /echo -e %% No active worlds.%; \
  /endif

/def -i to_active_or_prev_world = \
  /if (active_worlds !~ "") /to_active_world%; /return %?%; /endif%; \
  /let _next=%; \
  /while (prev_worlds !~ "") \
    /let _next=$(/pop prev_worlds)%; \
    /if (is_connected(_next)) /@fg %{_next}%; /return 1%; /endif%; \
  /done%; \
  /return 1
