;;; complete: completing the word before the cursor (spec 21-completion).
;;; The context is a pattern set over the input line; candidates are gathered
;;; as words and narrowed by /_complete_from_list. Loaded on first use, through
;;; /complete (completions.tf).
;;; /load -s

/load -o -q base.tf
/load -o -q kbfunc.tf
/load -o -q completions.tf

;; There is nothing to complete after a blank: the candidates would be taken
;; for the word itself.
/def -i ~gtf_complete = \
  /let _word=$(/~gtf_cursor_word)%; \
  /if (_word =~ "") \
    /@beep 1%; \
    /return 0%; \
  /endif%; \
  /complete_%{1-context} %{_word}
/def -i ~gtf_cursor_word = \
  /if (regmatch("[^ \\t]*$", kbhead())) /(echo({P0}))%; /endif

;; The longest common prefix; the first <min> characters are taken as matching.
;; After sorting, the first and last word differ the most.
/def -i common_prefix = \
  /let _sorted=%; \
  /(_sorted := list_sort(words({-1})))%; \
  /let _a=%; \
  /let _b=%; \
  /(_a := list_get(_sorted, 0), _b := list_get(_sorted, -1))%; \
  /let _i=$[{1}]%; \
  /while (_i < strlen(_a) & substr(_a, _i, 1) =~ substr(_b, _i, 1)) /(++_i)%; /done%; \
  /result substr(_a, 0, _i)

;; /_complete_from_list <partial> <candidates...>
/def -i ~gtf_default__complete_from_list = \
  /let _partial=%1%; \
  /let _matches=%; \
  /(_matches := list_new())%; \
  /foreach _word in words({-1})%; \
    /if (substr(_word, 0, strlen(_partial)) =~ _partial) \
      /(list_push(_matches, _word))%; \
    /endif%; \
  /done%; \
  /if (_need_unique) /(_matches := set_items(set_from(_matches)))%; /endif%; \
  /let _count=$[list_len(_matches)]%; \
  /let _new=%; \
  /if (_count == 0) \
    /@beep 1%; \
  /elseif (_count == 1) \
    /(_new := strcat(list_get(_matches, 0), _completion_suffix))%; \
    /if (regmatch("[\\p{L}\\p{N}_]$", _new)) /(_new := strcat(_new, " "))%; /endif%; \
  /else \
    /@beep 1%; \
    /let _all=$[list_join(_matches, " ")]%; \
    /let _new=$(/common_prefix $[strlen(_partial)] %{_all})%; \
    /if (_all =~ gtf_last_matches) /echo - %{_all}%; /endif%; \
    /set gtf_last_matches=%{_all}%; \
  /endif%; \
  /if (strlen(_new) > strlen(_partial)) \
    /(gtf__splice(kbpoint(), kbpoint(), substr(_new, strlen(_partial))))%; \
  /endif%; \
  /set _completion_suffix=%; \
  /set _need_unique=0
/~gtf_default _complete_from_list

/def -i ~gtf_default_complete_user_defined = /_complete_from_list %1 %{completion_list}
/~gtf_default complete_user_defined

/def -i ~gtf_default_complete_input_history = \
  /set _need_unique=1%; \
  /_complete_from_list %1 $[list_join(names("inputword"), " ")]
/~gtf_default complete_input_history

/def -i ~gtf_default_complete_dynamic = \
  /set _need_unique=1%; \
  /_complete_from_list %1 %{completion_list} $[list_join(names("inputword"), " ")]
/~gtf_default complete_dynamic

;;; Names the engine knows. A space in a world's name is offered as "_",
;; which finds the world.
/def -i gtf__world_words = \
  /let _words=%; \
  /(_words := list_new())%; \
  /foreach _name in {1}%; \
    /(list_push(_words, replace(" ", "_", _name)))%; \
  /done%; \
  /return list_join(_words, " ")
/def -i ~gtf_default_complete_worldname = /_complete_from_list %1 $[gtf__world_words(names("world"))]
/~gtf_default complete_worldname
/def -i ~gtf_default_complete_sockname = /_complete_from_list %1 $[gtf__world_words(names("socket"))]
/~gtf_default complete_sockname

;; The word may start with "$", "${" or "/" before the name.
/def -i ~gtf_default_complete_macroname = \
  /let _prefix=%; \
  /let _sigil=%; \
  /(_sigil := "^(\\$$\\{|\\$$|/)")%; \
  /if (regmatch(_sigil, {1})) /let _prefix=%{P1}%; /endif%; \
  /if (strchr(_prefix, "{") >= 0) /set _completion_suffix=}%; /endif%; \
  /set _need_unique=1%; \
  /let _start=$[substr({1}, strlen(_prefix))]%; \
  /let _candidates=%; \
  /(_candidates := list_new())%; \
  /foreach _name in names("macro", _start)%; \
    /(list_push(_candidates, strcat(_prefix, _name)))%; \
  /done%; \
  /_complete_from_list %1 $[list_join(_candidates, " ")]
/~gtf_default complete_macroname

;; Variables: the word, or what follows its last "%"; "%{" is closed.
/def -i ~gtf_default_complete_variable = \
  /let _last=%; \
  /(_last := "^(.*%%\\{?)?[^%%{]*$$")%; \
  /if (!regmatch(_last, {1})) /return 0%; /endif%; \
  /let _prefix=%{P1}%; \
  /if (substr(_prefix, strlen(_prefix) - 1) =~ "{") /set _completion_suffix=}%; /endif%; \
  /let _candidates=%; \
  /(_candidates := list_new())%; \
  /foreach _name in names("variable")%; \
    /(list_push(_candidates, strcat(_prefix, _name)))%; \
  /done%; \
  /_complete_from_list %1 $[list_join(_candidates, " ")]
/~gtf_default complete_variable

;;; Files and hosts.
/def -i ~gtf_default_complete_filename = \
  /let _typed=%1%; \
  /let _path=%; \
  /(_path := filename(_typed))%; \
  /if (!features("process")) /~gtf_listed_paths%; /return %?%; /endif%; \
  /let _safe=$[shell_quote(_path)]%; \
  /_complete_from_list %1 $(/quote -S -decho !ls -dp -- %{_safe}* 2>/dev/null %| /~gtf_typed_paths)
/~gtf_default complete_filename

;; Without a shell: the directory's names that start with the caller's partial
;; one. A directory's name ends in "/".
/def -i ~gtf_listed_paths = \
  /if (!regmatch("^(.*/)?([^/]*)$$", _path)) /return 0%; /endif%; \
  /let _dir=%{P1}%; \
  /let _start=%{P2}%; \
  /let _head=$[substr(_typed, 0, strlen(_typed) - strlen(_start))]%; \
  /let _paths=%; \
  /(_paths := list_new())%; \
  /foreach _name in gtf__dir(_dir =~ "" ? "." : _dir)%; \
    /if (strstr(_name, _start) == 0 & (_start !~ "" | substr(_name, 0, 1) !~ ".")) \
      /(list_push(_paths, strcat(_head, _name)))%; \
    /endif%; \
  /done%; \
  /_complete_from_list %{_typed} $[list_join(_paths, " ")]

;; Puts back the start of the path as the caller typed it.
/def -i ~gtf_typed_paths = \
  /let _names=%; \
  /(_names := list_new())%; \
  /foreach _line in gtf__lines("i")%; \
    /(list_push(_names, strcat(_typed, substr(_line, strlen(_path)))))%; \
  /done%; \
  /(echo(list_join(_names, " ")))

/def -i gtf__hosts = \
  /let _names=%; \
  /(_names := list_new())%; \
  /foreach _file in words("/etc/hosts ~/etc/hosts")%; \
    /foreach _line in gtf__file(_file)%; \
      /if (regmatch("^[ \\t]*[0-9a-fA-F.:%%]+[ \\t]+([^#]+)", _line)) \
        /(_names := list_concat(_names, words(replace(char(9), " ", {P1}))))%; \
      /endif%; \
    /done%; \
  /done%; \
  /return _names

/def -i ~gtf_default_complete_hostname = \
  /let _user=%; \
  /if (regmatch("^.*@", {1})) /let _user=%{P0}%; /endif%; \
  /let _candidates=%; \
  /(_candidates := list_new())%; \
  /foreach _host in gtf__hosts()%; \
    /(list_push(_candidates, strcat(_user, _host)))%; \
  /done%; \
  /set _need_unique=1%; \
  /_complete_from_list %1 $[list_join(_candidates, " ")]
/~gtf_default complete_hostname

;;; Which kind of completion the line asks for: the first pattern that matches.
;; The id is "<order> <kind>".
/def -i ~gtf_contexts = \
  /(gtf_context := patset_new("regexp"))%; \
  /foreach _id,_pattern in map_new( \
    "1 macroname","^/[^ ]*$", \
    "2 flagworld","-w[^ ]*$", \
    "3 variable","^/(set|let|setenv|unset|listvar|edvar) +[^ ]*$", \
    "4 filename","^/(load[^ ]*|save[^ ]*|lcd|cd|log) +[^ ]*$", \
    "5 macroname","^/(def|edit|edmac|reedit|undef|list) ", \
    "6 closefile","^/quote .*'\"[^\"]*$", \
    "7 quotefile","^/quote .*'[^ ]*$", \
    "8 quotemacro","^/quote .*`[^ ]*$", \
    "9 quoteshell","^/quote .*!", \
    "10 worldname","^/(world|connect|edworld) +[^ ]*$", \
    "11 sockname","^/fg +[^ ]*$", \
    "12 hostname","^/telnet +[^ ]*$", \
    "13 variable","^/(@test|expr) ", \
    "14 filename","^([^ ]*/[^ ]*|\\.[^ ]*|tiny\\.[^ ]*)$")%; \
    /(patset_add(gtf_context, _id, _pattern))%; \
  /done
/~gtf_contexts
/undef ~gtf_contexts

/def -i ~gtf_default_complete_context = \
  /let _word=%1%; \
  /if (strchr(_word, "@") >= 0) /complete_hostname %1%; /return %?%; /endif%; \
  /if (strchr(_word, "%%") >= 0) /complete_variable %1%; /return %?%; /endif%; \
  /if (strchr(_word, "$$") >= 0) /complete_macroname %1%; /return %?%; /endif%; \
  /let _kind=dynamic%; \
  /if (regmatch(" (.*)$", patset_first(gtf_context, kbhead()))) /let _kind=%{P1}%; /endif%; \
  /if (_kind =~ "flagworld") \
    /complete_worldname $[substr(_word, 2)]%; \
  /elseif (regmatch("^(close|quote)(file|macro|shell)$", _kind)) \
    /if ({P1} =~ "close") /set _completion_suffix="%; /endif%; \
    /let _part=%{P2}%; \
    /if (regmatch("[^'\"`!]*$", _word)) \
      /if (_part =~ "macro") /complete_macroname %{P0}%; \
      /else /complete_filename %{P0}%; \
      /endif%; \
    /endif%; \
  /else \
    /complete_%{_kind} %1%; \
  /endif
/~gtf_default complete_context
