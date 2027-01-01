;;; worlds: defining, going to, login, telnet, proxy, retry (spec 12-worlds).
;;; /addworld, /unworld, /listworlds and /connect are engine built-ins.
;;; /load -s

/load -o -q base.tf

/def -i ~gtf_adders = \
  /foreach _type in words("tiny lp lpp diku telnet")%; \
    /def -i add%{_type} = /@addworld -T%{_type} %%*%; \
  /done
/~gtf_adders
/undef ~gtf_adders

;; A name may hold spaces: the first world listed that is not DEFAULT, for the
;; caller's _name.
/def -i ~gtf_first_world = \
  /let _all=%; \
  /(_all := gtf__lines("i"))%; \
  /(_name := list_len(_all) > 1 & tolower(list_get(_all, 0)) =~ "default" \
    ? list_get(_all, 1) : list_len(_all) ? list_get(_all, 0) : "")

;; Switches to an open world, else connects; each takes its own options.
/def -i ~gtf_world = \
  /if (!getopts("nlqxfb", "")) /return 0%; /endif%; \
  /let _name=%1%; \
  /if (_name =~ "") /@listworlds -s %| /~gtf_first_world%; /endif%; \
  /let _words=$[{#}]%; \
  /if (_words > 1 & !(_words == 2 & regmatch("^[0-9]+$$", {2}))) \
    /let _spaced=$[world_info({*}, "name")]%; \
    /if (_spaced !~ "") /(_name := _spaced, _words := 1)%; /endif%; \
  /endif%; \
  /let _open=$[_words < 2 & _name !~ "" & is_open(_name)]%; \
  /let _flags=%; \
  /let _on=0%; \
  /foreach _flag in words(_open ? "n q" : "l q x f b")%; \
    /eval /@test _on := opt_%%{_flag}%; \
    /if (_on) /(_flags := strcat(_flags, "-", _flag, " "))%; /endif%; \
  /done%; \
  /if (_open) /@fg %{_flags}%{_name}%; \
  /elseif (_words < 2) /@connect %{_flags}$[replace(" ", "_", _name)]%; \
  /else /@connect %{_flags}%{*}%; \
  /endif

/def -i world = /~gtf_world %*

/def -i ~gtf_purge_listed = \
  /foreach _name in gtf__lines("i")%; \
    /@unworld $[replace(" ", "_", _name)]%; \
  /done

/def -i purgeworld = \
  /foreach _pattern in words({*})%; \
    /@listworlds -s %{_pattern} %| /~gtf_purge_listed%; \
  /done

/def -i telnet = \
  /let _name=%1,%{2-23}%; \
  /@addworld -Ttelnet %{_name} %1 %{2-23}%; \
  /@connect %{_name}

;;; Login. A redefined or removed hook changes what happens for its type.
/def -i gtf__quoted = /result strchr({1}, " ") >= 0 ? strcat(char(34), {1}, char(34)) : {1}

/def -i ~gtf_login_connect = \
  /(send(strcat("connect ", gtf__quoted(world_info("character")), " ", gtf__quoted(world_info("password")))))
/def -i ~gtf_login_lines = \
  /(send(world_info("character")), send(world_info("password")))

;; /~gtf_world_type <name> <type glob> <lp> [<login command>]
/def -i ~gtf_world_type = \
  /def -i -F -q -pmaxpri -mglob -T'%{2}' -h'WORLD' ~world_hook_%{1} = /set lp=%{3}%; \
  /if ({#} > 3) /def -i -F -q -pmaxpri -mglob -T'%{2}' -h'LOGIN' ~login_hook_%{1} = %{-3}%; /endif

/~gtf_world_type tiny {tiny|tiny.*} off /~gtf_login_connect
/~gtf_world_type prompt prompt on
/~gtf_world_type lp {lp|lp.*|diku|diku.*|aber|aber.*} on /~gtf_login_lines
/~gtf_world_type lpp {lpp|lpp.*} off /~gtf_login_lines
/undef ~gtf_world_type

/def -i -F -q -pmaxpri -mglob -T'{}' -h'LOGIN' ~default_login_hook = /~gtf_login_connect

;;; Telnet worlds answer the server's prompts. The library's PROMPT hooks are
;;; quiet (-q), so they only look: the prompt reaches the client as it came.
/def -i -F -q -pmaxpri -mglob -T'{telnet|telnet.*}' -h'WORLD' ~world_hook_telnet = /set lp=on

;; The first prompt after connecting turns local echo back on.
/def -i -F -q -pmaxpri -mglob -T'{telnet|telnet.*}' -h'CONNECT' ~con_hook_telnet = \
  /def -i -n1 -F -q -pmaxpri -h'PROMPT *' -w'%1' ~gtfrt_echo_%1 = /set localecho=on

/def -i -F -q -pmaxpri -mglob -T'{telnet|telnet.*}' -h'LOGIN' ~login_hook_telnet = \
  /let _world=%1%; \
  /foreach _ask,_field in map_new("login","character", "password","password")%; \
    /def -i -n1 -F -q -pmaxpri -mregexp -h'PROMPT (?i)^%{_ask}: *$$' -w'%{_world}' ~gtfrt_%{_ask}_%{_world} = \
      /(send(world_info("%{_field}")))%; \
  /done

;; A password prompt is never echoed.
/def -i -F -q -pmaxpri -mregexp -T'^telnet(\\..*)?$$' -h'PROMPT [Pp]assword: *$$' ~telnet_passwd = \
  /set localecho=off%; \
  /def -i -n1 -F -q -pmaxpri -h'SEND' ~gtfrt_echo_on = /set localecho=on

;;; A world with no type is watched for a few seconds for a login prompt.
;; The first pattern that matches a prompt names the type.
/def -i ~gtf_prompt_kinds = \
  /(patset_add(gtf_prompts, "telnet", "(?i)login: *$$", "regexp"))%; \
  /(patset_add(gtf_prompts, "prompt", "...+[?:] *$$", "regexp"))
/(gtf_prompts := patset_new())
/~gtf_prompt_kinds
/undef ~gtf_prompt_kinds

/def -i -F -q -pmaxpri -mglob -T'{}' -h'CONNECT' ~detect_worldtype_hook = \
  /let _safe=$[gtf__inert({1})]%; \
  /def -i -F -q -pmaxpri -h'PROMPT *' -w'%1' ~gtfrt_detect_%1 = /~gtfrt_detect %{_safe} %%*%; \
  /repeat -5 1 /@purge -i -msimple ~gtfrt_detect_%{_safe}

/def -i ~gtfrt_detect = \
  /let _world=%1%; \
  /let _prompt=%; \
  /(_prompt := {-1})%; \
  /let _type=$[patset_first(gtf_prompts, _prompt)]%; \
  /if (_type !~ "") \
    /echo -e %% This looks like $[_type =~ "telnet" ? "a telnet" : "an unterminated-prompt"] world, so I'm redefining it as one.  You should explicitly set the type with the -T"%{_type}" option of /addworld.%; \
    /@purge -i -msimple ~gtfrt_detect_%{_world}%; \
    /@addworld -T%{_type} %{_world}%; \
    /set lp=on%; \
    /if (_type =~ "telnet") /set localecho=on%; /endif%; \
  /endif

;;; Proxy
/def -i ~gtf_default_proxy_connect = /result strcat("telnet ", world_info("host"), " ", world_info("port"))
/~gtf_default proxy_connect

/def -i ~gtf_default_proxy_command = \
  /let _line=$(/proxy_connect)%; \
  /(send(_line))%; \
  /set localecho=on%; \
  /let _world=$[fg_world()]%; \
  /@trigger -hCONNECT %{_world}%; \
  /if (world_info("character") !~ "" & login !~ "off" & login !~ "0") /@trigger -hLOGIN %{_world}%; /endif
/~gtf_default proxy_command

/def -i -F -pmaxpri -h'PROXY' proxy_hook = /proxy_command

;;; Retry. gtf_retries holds the worlds being retried; the two hooks named
;;; after the world are what runs (WLD-31).
/def -i gtf__retries = /return gtf_retries =~ "" ? (gtf_retries := map_new()) : gtf_retries

/def -i retry = \
  /let _world=%1%; \
  /let _delay=%{2-60}%; \
  /let _glob=$[escape("'", gtf__literal(_world))]%; \
  /if (!regmatch("^[0-9]+([.:][0-9]+)*$$", _delay)) \
    /echo -e %% retry: invalid delay: %{_delay}%; \
    /return 0%; \
  /endif%; \
  /let _safe=$[gtf__inert(_world)]%; \
  /let _later=$[gtf__inert(_safe)]%; \
  /(gtf_retries := gtf__retries(), map_set(gtf_retries, _world, _delay))%; \
  /def -pmaxpri -F -q -h'CONFAIL %{_glob} *' ~retry_fail_%{_world} = \
    /repeat -%{_delay} 1 /@connect %{_later}%; \
  /def -pmaxpri -F -q -h'CONNECT %{_glob}' ~retry_succ_%{_world} = /retry_off %{_safe}%; \
  /@connect %{_world}

/def -i ~gtf_retry_stop = \
  /foreach _kind in words("fail succ")%; \
    /(macro_delete(gtf__ids(macro_query( \
      map_new("name", strcat("~retry_", _kind, "_", {*}))))))%; \
  /done%; \
  /(gtf_retries := gtf__retries(), map_del(gtf_retries, {*}))

/def -i retry_off = \
  /if ({#}) /~gtf_retry_stop %{*}%; /return 1%; /endif%; \
  /foreach _world in gtf__retries()%; \
    /~gtf_retry_stop %{_world}%; \
  /done

;;; A hint for a newcomer who types help with no world.
/def -i -F -q -pmaxpri -h'SEND help' send_help = \
  /if (fg_world() =~ "") \
    /echo -e %% You are not connected to a world.%; \
    /echo -e %% Use "/help" to get help.%; \
  /endif
