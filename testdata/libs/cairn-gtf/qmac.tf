;;; qmac: send a macro's definition as its file has it, comments and all, to
;;; the current world (spec 41, TOL-26). Not on web or mobile.
;;;   /qmac [<prefix>] <name>
;;; /load -s

/load -o -q base.tf
/load -o -q io.tf
/load -o -q quoter.tf
/if (gtf__handheld()) /exit%; /endif

;; The files searched (the same text once): the macro's own, ~/.tfrc, *.tf and tiny.*
;; here, and the library's *.tf.
/def -i gtf__qmac_files = \
  /let _cwd=$(/pwd)%; \
  /let _files=%; \
  /(_files := list_new())%; \
  /foreach _macro in macro_query(map_new("name", {1}))%; \
    /if (map_get(_macro, "source") !~ "") /(list_push(_files, map_get(_macro, "source")))%; /endif%; \
  /done%; \
  /(list_push(_files, strcat(HOME, "/.tfrc")))%; \
  /foreach _file in gtf__dir(_cwd)%; \
    /if (regmatch("\\.tf$$|^tiny\\.", _file)) /(list_push(_files, strcat(_cwd, "/", _file)))%; /endif%; \
  /done%; \
  /foreach _file in gtf__dir(TFLIBDIR)%; \
    /if (regmatch("\\.tf$$", _file)) /(list_push(_files, strcat(TFLIBDIR, "/", _file)))%; /endif%; \
  /done%; \
  /result _files

;; A definition runs from its /def line to the first line, not a comment, that
;; does not end in a backslash.
/def -i qmac = \
  /if (!{#}) /echo -e %% usage: /qmac [<prefix>] <name>%; /return 0%; /endif%; \
  /let _prefix=%; \
  /~gtf_prefix qmac_prefix %{-L}%; \
  /let _start=$[strcat("^/def(?: .*)? ", escape("\\\\.[]^$$*+?(){}|", {L}), "[ \\t]*=")]%; \
  /let _seen=%; \
  /(_seen := set_new())%; \
  /let _found=0%; \
  /let _files=%; \
  /(_files := gtf__qmac_files({L}))%; \
  /foreach _file in _files%; \
    /let _lines=%; \
    /(_lines := gtf__file(_file))%; \
    /let _text=$[list_join(_lines, char(10))]%; \
    /if (!set_has(_seen, _text)) \
      /(set_add(_seen, _text))%; \
      /let _inside=0%; \
      /foreach _line in _lines%; \
        /if (regmatch(_start, _line)) /(_inside := 1)%; /(++_found)%; /endif%; \
        /if (_inside) \
          /(send(strcat(_prefix, " ", _line)))%; \
          /if (_line !~ "" & substr(_line, 0, 1) !~ ";" & substr(_line, -1) !~ "\\") /(_inside := 0)%; /endif%; \
        /endif%; \
      /done%; \
    /endif%; \
  /done%; \
  /return _found
