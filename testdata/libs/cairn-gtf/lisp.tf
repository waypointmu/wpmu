;;; lisp: words as lists (spec 40-text, TXT-0x).
;;; /load -s

/load -o -q base.tf

/def -i car = /result {1}
/def -i cadr = /result {2}
/def -i caddr = /result {3}
/def -i cdr = /result {-1}
/def -i cddr = /result {-2}
/def -i cdddr = /result {-3}
/def -i length = /result {#}

/def -i reverse = /result list_join(list_reverse(words({*})), " ")

/def -i unique = \
  /result strcat(list_join(set_items(set_from(words({*}))), " "), " ")

/def -i remove = \
  /let _out=%; \
  /foreach _word in words({-1})%; \
    /if (_word !~ {1}) /(_out := strcat(_out, " ", _word))%; /endif%; \
  /done%; \
  /result _out

;; The command is one word; each argument reaches it as data.
/def -i mapcar = \
  /let _command=%1%; \
  /foreach _word in words({-1})%; \
    /eval %{_command} %%{_word}%; \
  /done

/def -i maplist = \
  /let _command=%1%; \
  /shift%; \
  /while ({#}) \
    /eval %{_command} %%{*}%; \
    /shift%; \
  /done
