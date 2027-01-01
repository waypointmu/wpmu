;;; tfstatus: the status bar fields and /clock (spec 30-status).
;;; status_add, status_rm and status_edit are engine built-ins.
;;; /load -s

/load -o -q base.tf

/set std_clock_format=%H:%M
/if (clock_format =~ "") /set clock_format=%H:%M%; /endif
/set status_field_defaults=@more:8:Br :1 @world :1 @read:6 :1 @active:11 :1 @log:5 :1 @mail:6 :1 insert:6 :1 kbnum:4 :1 @clock:5

/set status_std_int_more=gtf__more_field()
/set status_std_int_world=fg_world() =~ "" ? "(no world)" : strcat(!is_open(fg_world()) ? "!" : "",  fg_world())
/set status_std_int_read=nread() ? "(Read)" : ""
/set status_std_int_active=nactive() ? strcat("(Active:", pad(nactive(), 2), ")") : ""
/set status_std_int_log=nlog() ? "(Log)" : ""
/set status_std_int_mail=!nmail() ? "" : nmail() == 1 ? "(Mail)" : strcat("Mail ", pad(nmail(), 2))
/set status_std_int_clock=ftime(clock_format)
/set status_std_var_insert=insert ? "" : "(Over)"

;; A count in at most four columns.
/def -i gtf__count = /result {1} < {2} ? {1} : strcat({1} / 1000, "k")

;; The @more field is empty unless output is limited or paused.
/def -i gtf__more_field = \
  /@limit%; \
  /if (!{?} & !morepaused()) /result ""%; /endif%; \
  /result status_int_more()

;; Text for the @more field.
/def -i status_int_more = \
  /@limit%; \
  /if ({?} & !morepaused()) /result "LIMIT ON"%; /endif%; \
  /let _new=$[moresize("n")]%; \
  /let _old=$[moresize() - _new]%; \
  /if (_old > 0) \
    /result strcat(morepaused() ? " " : "L", pad(gtf__count(_old, 1000), 3), "+", pad(gtf__count(_new, 1000), 3))%; \
  /endif%; \
  /result strcat(morepaused() ? "More" : "LIM ", pad(gtf__count(_new, 10000), 4))

/def -i gtf__layouts = /return gtf_layouts =~ "" ? (gtf_layouts := map_new()) : gtf_layouts

/def -i status_defaults = \
  /set clock_format=$[std_clock_format]%; \
  /~gtf_status_fields

;; The fields and their texts; clock_format is left alone.
/def -i ~gtf_status_fields = \
  /foreach _field in words("more world read active log mail clock")%; \
    /eval /@test status_int_%%{_field} := status_std_int_%%{_field}%; \
  /done%; \
  /(status_var_insert := status_std_var_insert)%; \
  /@status_add -c %{status_field_defaults}

/~gtf_status_fields

/def -i status_save = /(gtf__layouts(), map_set(gtf_layouts, {1}, status_fields()))

/def -i status_restore = \
  /if (!map_has(gtf__layouts(), {1})) \
    /echo -e %% No saved status "%1".%; \
    /return 1%; \
  /endif%; \
  /@status_add -c $[map_get(gtf_layouts, {1})]

/def -i clock = \
  /let _arg=%{*-on}%; \
  /if (set_has(set_from(words("0 off no")), tolower(_arg))) \
    /@status_rm @clock%; \
    /return 1%; \
  /endif%; \
  /if (!set_has(set_from(words("1 on yes")), tolower(_arg))) /set clock_format=%{_arg}%; /endif%; \
  /let _width=$[strlen(ftime(clock_format))]%; \
  /if (regmatch("(^| )@clock(:|$$| )", status_fields())) /@status_edit @clock:%{_width}%; \
  /else /@status_add @clock:%{_width}%; \
  /endif
