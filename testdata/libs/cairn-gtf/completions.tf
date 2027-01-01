;;; completions: the switch for completion (spec 21-completion). It is off until
;;; /completions on, and never there on web or mobile. The completers are in
;;; complete.tf, which is not loaded until one is used.
;;; /load -s

/load -o -q base.tf

;; /completions [on|off]
/def -i completions = \
  /if (gtf__handheld() & {*} !~ "off") \
    /echo -e %% Completion is not available on web or mobile.%; \
    /return 0%; \
  /endif%; \
  /if (!{#}) /echo -e %% Completion is $[gtf__completing() ? "on" : "off"].%; \
  /elseif ({*} =~ "on" | {*} =~ "off") /set gtf_completions=%{*}%; \
  /else \
    /echo -e %% usage: /completions [on|off]%; \
    /return 0%; \
  /endif%; \
  /return 1

;; /complete [<kind>] runs /complete_<kind>, context by default.
/def -i complete = \
  /if (gtf__completing()) /~gtf_complete %{*}%; \
  /elseif (gtf__handheld()) /echo -e %% Completion is not available on web or mobile.%; /return 0%; \
  /else /echo -e %% Completion is off; /completions on to enable.%; /return 0%; \
  /endif

/def -i key_esc_tab = /complete
