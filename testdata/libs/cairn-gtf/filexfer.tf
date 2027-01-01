;;; filexfer: /getfile and /putfile through a server-side line editor.
;;;   /getfile[_MUCK|_UNIX|_LP] <file> <object>
;;;   /putfile[_MUCK|_UNIX|_LP] <file> <object>
;;; Without a suffix the editor is the MUCK one. A downloaded file holds the
;;; lines as received. One download at a time.
;;; An editor is a table entry: what to send ({o} is the object) and the lines
;;; that start and end the listing.
;;; /load -s

/load -o -q base.tf

/def -i ~gtf_editors = \
  /(gtf_editors := map_new( \
    "MUCK", map_new("get", list_new("@edit {o}", "1 99999 l", "q"), "begin", "Entering editor.", "end", "Editor exited.", \
                    "open", list_new("@edit {o}", "i"), "close", list_new(".", "q")), \
    "UNIX", map_new("get", list_new("cat {o}; echo GETFILE DONE"), "begin", "", "end", "GETFILE DONE", \
                    "open", list_new("ed {o}", "1,$$d", "a"), "close", list_new(".", "w", "q")), \
    "LP",   map_new("get", list_new("ed {o}", "1,$$p", "q"), "begin", "", "end", "Exit from ed.", \
                    "open", list_new("ed {o}", "1,$$d", "a"), "close", list_new(".", "w", "q"))))%; \
  /foreach _kind,_editor in gtf_editors%; \
    /def -i getfile_%{_kind} = /~gtf_getfile %{_kind} %%*%; \
    /def -i putfile_%{_kind} = /~gtf_putfile %{_kind} %%*%; \
  /done
/~gtf_editors
/undef ~gtf_editors

/def -i getfile = /getfile_MUCK %*
/def -i putfile = /putfile_MUCK %*

;; Sends the list of commands, with the object's name in them.
/def -i ~gtf_editor_send = \
  /foreach _command in map_get(map_get(gtf_editors, _kind), {1})%; \
    /(send(replace("{o}", _object, _command)))%; \
  /done

/def -i ~gtf_usage = /echo -e %% usage: /%1 <file> <object>

/def -i ~gtf_getfile = \
  /let _kind=%1%; \
  /let _object=%3%; \
  /if ({#} < 3) /~gtf_usage getfile_%{_kind}%; /return 0%; /endif%; \
  /~gtf_get_stop%; \
  /set gtf_get_h=$[tfopen({2}, "w")]%; \
  /if (gtf_get_h < 0) /unset gtf_get_h%; /return 0%; /endif%; \
  /(gtf_get_begin := map_get(map_get(gtf_editors, _kind), "begin"), \
    gtf_get_end := map_get(map_get(gtf_editors, _kind), "end"))%; \
  /let _world=$[fg_world()]%; \
  /let _on=%; \
  /if (_world !~ "") /(_on := strcat("-w'", _world, "'"))%; /endif%; \
  /def -i -pmaxpri -mregexp -t'^' %{_on} ~gtfrt_get_line = /~gtfrt_get_take%; \
  /set gtf_get_serial=$[gtf_get_serial + 1]%; \
  /repeat -%{getfile_timeout-60} 1 /~gtfrt_get_expire %{gtf_get_serial}%; \
  /~gtf_editor_send get

;; Runs in the trigger, where %PR after matching "^" is the line.
/def -i ~gtfrt_get_take = \
  /let _line=%; \
  /(_line := {PR})%; \
  /if (gtf_get_begin !~ "") \
    /if (_line =~ gtf_get_begin) /set gtf_get_begin=%; /endif%; \
    /echo - %{_line}%; \
  /elseif (_line =~ gtf_get_end) \
    /~gtf_get_stop%; \
    /echo - %{_line}%; \
  /else \
    /(tfwrite(gtf_get_h, _line), substitute("", "g"))%; \
  /endif

/def -i ~gtf_get_stop = \
  /if (gtf_get_h !~ "") \
    /@purge -i -msimple ~gtfrt_get_line%; \
    /(tfclose(gtf_get_h))%; \
    /unset gtf_get_h%; \
  /endif

;; A download whose end line never comes is dropped, and the gag with it.
/def -i ~gtfrt_get_expire = \
  /if ({1} == gtf_get_serial & gtf_get_h !~ "") \
    /~gtf_get_stop%; \
    /echo -e %% getfile: no end of listing; gave up.%; \
  /endif

;; Nothing is sent when the file cannot be opened, so a mistyped name does not
;; empty the object.
/def -i ~gtf_putfile = \
  /let _kind=%1%; \
  /let _object=%3%; \
  /if ({#} < 3) /~gtf_usage putfile_%{_kind}%; /return 0%; /endif%; \
  /let _h=$[tfopen({2}, "r")]%; \
  /if (_h < 0) /return 0%; /endif%; \
  /~gtf_editor_send open%; \
  /foreach _line in gtf__lines(_h)%; \
    /(send(_line))%; \
  /done%; \
  /(tfclose(_h))%; \
  /~gtf_editor_send close
