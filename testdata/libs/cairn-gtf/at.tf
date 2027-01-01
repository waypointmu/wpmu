;;; at: run a command once at a date and time (spec 40, TXT-4x).
;;; /load -s

/load -o -q base.tf

/def -i at = \
  /let _verbose=0%; \
  /if ({1} =~ "-v") /(_verbose := 1)%; /shift%; /endif%; \
  /let _year=%; \
  /let _month=%; \
  /let _day=%; \
  /if (regmatch("^(([0-9]+)[-/])?([0-9][0-9]?)[-/]([0-9][0-9]?)$", {1})) \
    /(_year := {P2}, _month := {P3}, _day := {P4})%; \
    /shift%; \
  /endif%; \
  /if (!regmatch("^([0-9][0-9]?):([0-9][0-9])(?::([0-9][0-9])(?:\\.([0-9]+))?)?$", {1})) \
    /echo -e %% Usage: /at [-v] [[yyyy-]mm-dd] hh:mm[:ss[.uuuuuu]] command%; \
    /return 0%; \
  /endif%; \
  /let _clock=%; \
  /(_clock := list_new({P1} + 0, {P2} + 0, {P3} + 0, {P4} =~ "" ? 0 : substr(strcat({P4}, "000000"), 0, 6) + 0))%; \
  /shift%; \
  /let _now=$[time()]%; \
  /let _dated=$[_month !~ ""]%; \
  /let _yeared=$[_year !~ ""]%; \
  /if (!_yeared) /(_year := ftime("%%Y", _now))%; /endif%; \
  /if (_year < 100) /(_year := _year + 2000)%; /endif%; \
  /if (!_dated) /(_month := ftime("%%m", _now), _day := ftime("%%d", _now))%; /endif%; \
  /let _when=0%; \
  /(_when := gtf__moment(0, 0))%; \
  /if (_when <= _now) \
    /if (_yeared) \
      /echo -e %% /at: date and time must be in the future.%; \
      /return 0%; \
    /endif%; \
    /(_when := _dated ? gtf__moment(1, 0) : gtf__moment(0, 1))%; \
  /endif%; \
  /if (_verbose) \
    /let _shown=%; \
    /(_shown := ftime("%%Y-%%m-%%d %%H:%%M:%%S.%%.", _when))%; \
    /echo -e %% /at: %{_shown}%; \
  /endif%; \
  /@repeat -$[_when - time()] 1 %*

;; The caller's date and clock, so many years and days later.
/def -i gtf__moment = \
  /return mktime(_year + {1}, _month + 0, _day + {2}, list_get(_clock, 0), list_get(_clock, 1), list_get(_clock, 2), list_get(_clock, 3))
