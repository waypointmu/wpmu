;;; textencode: text safe for names (spec 40-text, TXT-1x).
;;; ascii() and char() work in code points, so any alphabet round-trips.
;;; /load -s

/def -i textencode = \
  /let _in=%; \
  /let _out=%; \
  /(_in := {*}, _out := list_new())%; \
  /while (regmatch("[^A-Za-z0-9]", _in)) \
    /(list_push(_out, {PL}), list_push(_out, strcat("_", ascii({P0}), "_")), _in := {PR})%; \
  /done%; \
  /(list_push(_out, _in))%; \
  /result list_join(_out, "")

/def -i textdecode = \
  /let _in=%; \
  /let _out=%; \
  /(_in := {*}, _out := list_new())%; \
  /while (regmatch("_([0-9]+)_", _in)) \
    /(list_push(_out, {PL}), list_push(_out, char({P1} + 0)), _in := {PR})%; \
  /done%; \
  /(list_push(_out, _in))%; \
  /result list_join(_out, "")
