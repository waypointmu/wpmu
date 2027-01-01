;;; tools: put things in the input line for editing, and /name (spec 41, TOL-0x).
;;; /load -s

/load -o -q base.tf
/load -o -q io.tf

;; The /def line of a macro, without its number.
/def -i edmac = \
  /let _line=$(/@list -i -msimple %1)%; \
  /let _parts=%; \
  /(_parts := gtf__listed(_line))%; \
  /grab $[list_get(_parts, 1)]

/def -i reedit = /edmac %*

/def -i getline = \
  /let _n=%1%; \
  /grab $(/@recall -i -q %{_n}-%{_n})

/def -i edvar = \
  /if (!gtf__varname({1})) /return 0%; /endif%; \
  /eval /grab /set %1=%%{%1}

;; The fields become string constants in one step, as a list written in JSON.
/def -i edworld = \
  /let _fields=%; \
  /(_fields := list_new())%; \
  /foreach _field in words("name type host port character password mfile")%; \
    /(list_push(_fields, strcat(world_info({1}, _field))))%; \
  /done%; \
  /let _text=$[json_encode(_fields)]%; \
  /grab /test addworld($[substr(_text, 1, strlen(_text) - 2)])

/def -i name = \
  /let _new=%{1}%; \
  /if (_new =~ "") /(_new := world_info("character"))%; /endif%; \
  /let _type=$[tolower(world_info("type"))]%; \
  /if (_type =/ "tiny.mush*") \
    /(send(strcat("@name me=", _new)))%; \
    /return 1%; \
  /endif%; \
  /if (_type !/ "tiny*") /echo -e %% name: Assuming this is a TinyMUD-like server.%; /endif%; \
  /(send(strcat("@name me=", _new, " ", world_info("password"))))
