;;; alias: typed words that run commands (spec 41, TOL-4x).
;;; An alias is two macros: ~alias_body_<name> and the SEND hook
;;; ~alias_call_<name>. They are the only record.
;;; /load -s

/load -o -q base.tf

/if (alias =~ "old") \
  /echo Note: you have alias=old, so argument substitutions will follow the old style, where %1 is the alias name, %2 is the first argument, etc.%; \
/endif

/def -i alias = \
  /if ({#} < 2) \
    /@list -i ~alias_body_%{1-*} %| /~gtf_alias_lines%; \
    /return 1%; \
  /endif%; \
  /let _name=%1%; \
  /let _glob=$[escape("'", gtf__literal(_name))]%; \
  /def -i ~alias_body_%{_name} = %{-1}%; \
  /def -i -h'SEND {%{_glob}}*' ~alias_call_%{_name} = /~gtfrt_alias_run $[gtf__inert(_name)] %%*

;; The body gets the words after the alias; in the old style, the alias too.
/def -i ~gtfrt_alias_run = \
  /if (alias =~ "old") /~alias_body_%1 %-1%; \
  /else /~alias_body_%1 %-2%; \
  /endif

/def -i ~gtf_alias_lines = \
  /foreach _line in gtf__lines("i")%; \
    /~listalias %{_line}%; \
  /done

;; /~listalias <listing line of a body>
/def -i ~listalias = \
  /if (regmatch("~alias_body_([^ ]+) = ?(.*)$", {*})) /echo - /alias %{P1} %{P2}%; /endif

/def -i unalias = \
  /if (!gtf__defined(strcat("~alias_body_", {1}))) \
    /echo -e %% unalias: "%{1}": no such alias%; \
    /return 0%; \
  /endif%; \
  /@purge -i -msimple ~alias_call_%{1}%; \
  /@purge -i -msimple ~alias_body_%{1}

/def -i purgealias = \
  /let _mine=%; \
  /let _calls=%; \
  /~gtf_nums _mine -i ~alias_body_*%; \
  /~gtf_nums _calls -i ~alias_call_*%; \
  /(_mine := set_union(_mine, _calls))%; \
  /~gtf_drop
