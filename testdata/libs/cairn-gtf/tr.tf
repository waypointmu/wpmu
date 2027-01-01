;;; tr: translate characters by position (spec 40-text, TXT-13).
;;; A map from each character to its partner; no partner means delete.
;;; /load -s

/def -i tr = \
  /let _from=%1%; \
  /let _to=%2%; \
  /let _in=%; \
  /let _out=%; \
  /let _char=%; \
  /let _table=%; \
  /let _i=0%; \
  /(_table := map_new())%; \
  /while (_i < strlen(_from)) \
    /(_char := substr(_from, _i, 1))%; \
    /if (!map_has(_table, _char)) /(map_set(_table, _char, substr(_to, _i, 1)))%; /endif%; \
    /(++_i)%; \
  /done%; \
  /(_in := {-2}, _i := 0)%; \
  /while (_i < strlen(_in)) \
    /(_char := substr(_in, _i, 1), _out := strcat(_out, map_get(_table, _char, _char)), ++_i)%; \
  /done%; \
  /result _out
