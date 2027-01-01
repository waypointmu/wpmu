;;; map: record a path while walking and replay it (spec 42, MOV-0x).
;;; /load -s

/load -o -q base.tf

/def -i mark = \
  /echo -e %% Will start mapping here.%; \
  /set path=%; \
  /def -i -F -q -p9999 -mregexp -h'SEND ^(n|s|e|w|ne|sw|nw|se|u|d)$$' _map_hook = /map %%1%; \
  /def -i -F -q -h'user:gtf_move' ~gtfrt_map_move = /map %%*

/def -i map = /set path=$[strcat(path, " ", {*})]

;; Sends a line without SEND hooks, so it is not recorded.
/def -i _map_send = /@send - %*

/def -i path = /echo -e %% Path: %{path}

/def -i unpath = \
  /let _steps=%; \
  /(_steps := words(path))%; \
  /set path=$[list_join(list_slice(_steps, 0, list_len(_steps) ? list_len(_steps) - 1 : 0), " ")]

/def -i unmark = \
  /@purge -i -msimple _map_hook%; \
  /@purge -i -msimple ~gtfrt_map_move%; \
  /set path=%; \
  /echo -e %% Mapping disabled.

;; /_revert_aux <direction opposite ...>: walks the last step back.
/def -i _revert_aux = \
  /let _pairs=%; \
  /(_pairs := words({*}))%; \
  /let _step=$(/last %{path})%; \
  /let _at=$[list_find(_pairs, _step)]%; \
  /if (_at < 0) \
    /echo -e %% Don't know how to revert from "%{_step}".%; \
    /return 0%; \
  /endif%; \
  /unpath%; \
  /_map_send $[list_get(_pairs, mod(_at, 2) ? _at - 1 : _at + 1)]

/def -i revert = /_revert_aux n s  e w  ne sw  nw se  u d

/def -i savepath = \
  /if ({#}) /def -i %1 = /dopath $[gtf__inert(path)]%; /endif

;; A number before another item repeats it.
/def -i dopath = \
  /let _times=1%; \
  /let _item=%; \
  /while ({#}) \
    /if ({#} > 1 & regmatch("^[0-9]+$", {1})) \
      /(_times := {1} + 0)%; \
    /else \
      /(_item := {1})%; \
      /while (_times > 0) \
        /if (substr(_item, 0, 1) =~ "/") /eval -s0 %{_item}%; \
        /else /(send(_item))%; \
        /endif%; \
        /(--_times)%; \
      /done%; \
      /(_times := 1)%; \
    /endif%; \
    /shift%; \
  /done
