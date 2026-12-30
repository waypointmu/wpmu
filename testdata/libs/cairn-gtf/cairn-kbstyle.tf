;;; Keyboard style for the graphical front end (spec 52-cairn-keys, CKY-1x).
;;; A style is the set of default bindings it takes away.
;;; /load -s

/load -o -q base.tf
/load -o -q kbbind.tf

/if (kbstyle_pc =~ "") /set kbstyle_pc=^A ^F ^Y%; /endif
/if (kbstyle_web =~ "") /set kbstyle_web=^A ^B ^D ^E ^F ^K ^N ^P ^R ^T ^U ^W ^Y%; /endif

;; The bindings a style took away, with the commands they ran.
/if (cairn_unbound =~ "") /(cairn_unbound := map_new())%; /endif

/def -i cairn__guess_style = \
  /let _os=%{gtf_os}%; \
  /if (_os =~ "") \
    /(_os := OS =~ "Windows_NT" ? "windows" : HOME =/ "/Users/*" ? "darwin" : HOME =/ "{/home/*|/root*}" ? "linux" : "")%; \
  /endif%; \
  /return map_get(map_new("js","web", "darwin","mac", "windows","pc", "linux","pc"), _os, "tf")

;; /kbstyle_unbind <sequence>: takes a default binding away, to be put back by
;; the next /kbstyle_apply. One the person has bound to something else stays.
/def -i ~gtf_default_kbstyle_unbind = \
  /let _seq=%1%; \
  /ismacro -msimple -b"%{_seq}"%; \
  /if ({?}) \
    /let _default=$[map_get(gtf_bindings, _seq, _seq =~ "^W" ? "/dokey_bword" : "")]%; \
    /if (_default !~ "" & !cairn__rebound(_seq, _default)) \
      /(map_set(cairn_unbound, _seq, _default))%; \
      /@unbind %{_seq}%; \
    /endif%; \
  /endif
/~gtf_default kbstyle_unbind

;; /kbstyle_apply [auto|pc|mac|web|tf]: the style asked for by default.
/def -i ~gtf_default_kbstyle_apply = \
  /let _style=%{1-$[cairn__wanted_style()]}%; \
  /if (_style =~ "auto") /let _style=$[cairn__guess_style()]%; /endif%; \
  /foreach _seq,_command in cairn_unbound%; \
    /~bind_if_not_bound %{_seq} %{_command}%; \
  /done%; \
  /(cairn_unbound := map_new())%; \
  /set keyboard_profile=%{_style}%; \
  /let _keys=%{_style}%; \
  /if (_keys =~ "pc") /let _keys=%{kbstyle_pc}%; \
  /elseif (_keys =~ "web") /let _keys=%{kbstyle_web}%; \
  /else /return 1%; \
  /endif%; \
  /foreach _seq in words(_keys)%; \
    /kbstyle_unbind %{_seq}%; \
  /done
/~gtf_default kbstyle_apply

;; The person has bound a key of the defaults to something else: it stays.
/def -i cairn__rebound = \
  /foreach _binding in macro_query(map_new("bind", {1}))%; \
    /if (map_get(_binding, "body") !~ {2}) /return 1%; /endif%; \
  /done%; \
  /return 0

;; The style as shown: "auto" with what it came to.
/def -i cairn__style_name = \
  /if (keyboard_style =~ "" | keyboard_style =~ "auto") /result strcat("auto (", cairn__guess_style(), ")")%; /endif%; \
  /result keyboard_style

;; The style keyboard_style asks for.
/def -i cairn__wanted_style = \
  /return keyboard_style =~ "" | keyboard_style =~ "auto" ? cairn__guess_style() : keyboard_style

;; Once the person's files have run: they may have chosen another style, or
;; redefined what applies it.
/def -i cairn__restyle = /kbstyle_apply

/def -i keyboard = \
  /if (!{#}) \
    /echo -e %% Keyboard style: $[cairn__style_name()]. Change it with /keyboard auto|pc|mac|tf.%; \
    /return 1%; \
  /endif%; \
  /if (!set_has(set_from(words("auto pc mac tf")), {1})) \
    /echo -e %% /keyboard: auto, pc, mac or tf.%; \
    /return 0%; \
  /endif%; \
  /set keyboard_style=%{1}%; \
  /kbstyle_apply %{1}%; \
  /echo -e %% Keyboard style: $[cairn__style_name()].

/def -i ~gtf_attach_cairn_kbstyle = /kbstyle_apply
/~gtf_on_keyboard ~gtf_attach_cairn_kbstyle
;; Bound with the others when a keyboard comes; the style goes last.
/test gtf_key_parts := strcat(replace(" cairn_kbstyle", "", gtf_key_parts), " cairn_kbstyle")
