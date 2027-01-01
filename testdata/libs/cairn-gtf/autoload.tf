;;; autoload: load a file the first time one of its commands is used.
;;;   /autoload <file> <name>...   each name stands in for <file>
;;;   /autoload                    lists what is still to be loaded
;;;   /autoload -r <name>...       removes stand-ins
;;;   /autoload -r -f <file>       removes every stand-in of <file>
;;; A stand-in is an invisible macro whose body is "/@loadcall <file>". The
;;; engine then loads the file and goes on as the macro it defines, with the
;;; same parameters, as a command or a function. It loads with the authority of
;;; whoever declared it, and a macro defined in the meantime is kept. A name
;;; that is a macro already is left alone. /require <file> loads one up front,
;;; and a host that sets gtf_autoload=0 before loading the library gets all
;;; of the library's up front.
;;; /load -s

/load -o -q base.tf

;; Fills the caller's _found with a list of list_new(name, file).
/def -i ~gtf_standins = \
  /(_found := list_new())%; \
  /foreach _line in macro_lines(macro_select('-i -mglob = /@loadcall *'))%; \
    /if (regmatch("^/def (?:-[^ ]+ )*([^ ]+) = /@loadcall (.+)$$", _line)) \
      /(list_push(_found, list_new({P1}, {P2})))%; \
    /endif%; \
  /done

/def -i ~gtf_autoload_list = \
  /let _found=%; \
  /~gtf_standins%; \
  /let _files=%; \
  /(_files := map_new())%; \
  /foreach _each in _found%; \
    /(map_set(_files, list_get(_each, 1), \
      strcat(map_get(_files, list_get(_each, 1), ""), " ", list_get(_each, 0))))%; \
  /done%; \
  /foreach _file,_names in _files%; \
    /echo - /autoload %{_file}%{_names}%; \
  /done

;; Only a stand-in is ever removed.
/def -i ~gtf_autoload_remove = \
  /if ({1} =~ "-f") \
    /let _found=%; \
    /~gtf_standins%; \
    /let _gone=0%; \
    /foreach _each in _found%; \
      /if (list_get(_each, 1) =~ {-1}) \
        /@undef $[list_get(_each, 0)]%; \
        /(++_gone)%; \
      /endif%; \
    /done%; \
    /if (!_gone) /echo -e %% autoload: nothing is to be loaded from %{-1}.%; /endif%; \
    /return _gone%; \
  /endif%; \
  /let _status=1%; \
  /foreach _name in words({*})%; \
    /if (gtf__standin(_name)) /@undef %{_name}%; \
    /else \
      /echo -e %% autoload: %{_name} is not set to autoload.%; \
      /(_status := 0)%; \
    /endif%; \
  /done%; \
  /return _status

/def -i autoload = \
  /if (!{#}) /~gtf_autoload_list%; /return 1%; /endif%; \
  /if ({1} =~ "-r") /~gtf_autoload_remove %{-1}%; /return %?%; /endif%; \
  /if ({#} < 2) \
    /echo -e %% usage: /autoload <file> <name>...%; \
    /return 0%; \
  /endif%; \
  /let _file=%1%; \
  /foreach _name in words({-1})%; \
    /if (!gtf__defined(_name)) /def -i %{_name} = /@loadcall %{_file}%; \
    /elseif (!gtf__theirs(_name) | gtf__standin(_name)) /def -i %{_name} = /@loadcall %{_file}%; \
    /endif%; \
  /done

;; Loads every file a name still stands in for.
/def -i ~gtf_autoload_all = \
  /let _found=%; \
  /~gtf_standins%; \
  /foreach _each in _found%; \
    /require -q $[list_get(_each, 1)]%; \
  /done
