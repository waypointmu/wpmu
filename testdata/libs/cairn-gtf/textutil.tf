;;; textutil: filters for %| pipes (spec 40-text, TXT-2x).
;;; Each reads the whole stream into a list; /_grep (base) does the matching.
;;; /load -s

/load -o -q base.tf

/if (gtf__defined("_fgrep")) /echo -e % Warning: textutil.tf and grep.tf have conflicting defintions.%; /endif

;; /~gtf_filter <command>: the options and pattern, then the test.
/def -i fgrep = \
  /if (!getopts("cvi", "")) /return 0%; /endif%; \
  /let _pattern=%; \
  /(_pattern := opt_i ? tolower({*}) : {*})%; \
  /_grep (strstr(opt_i ? tolower(_line) : _line, _pattern) >= 0) != !!opt_v

/def -i grep = \
  /if (!getopts("cvi", "")) /return 0%; /endif%; \
  /let _pattern=%; \
  /(_pattern := {*})%; \
  /_grep (_line =/ _pattern) != !!opt_v

/def -i egrep = \
  /if (!getopts("cvi", "")) /return 0%; /endif%; \
  /let _pattern=%; \
  /(_pattern := opt_i ? tolower({*}) : {*})%; \
  /_grep !!regmatch(_pattern, opt_i ? tolower(_line) : _line) != !!opt_v

;; The named stream, else the pipe.
/def -i gtf__input = /return gtf__lines({1} =~ "" ? "i" : {1})

/def -i head = \
  /if (!getopts("n#", 10)) /return 0%; /endif%; \
  /let _to=o%; \
  /let _lines=%; \
  /(_lines := list_slice(gtf__input({*}), 0, opt_n))%; \
  /~gtf_emit%; \
  /return 1

/def -i wc = \
  /if (!getopts("lwc", "")) /return 0%; /endif%; \
  /if (!(opt_l | opt_w | opt_c)) /(opt_l := opt_w := opt_c := 1)%; /endif%; \
  /let _lines=%; \
  /(_lines := gtf__input({*}))%; \
  /let _words=%; \
  /(_words := words(replace(char(9), " ", list_join(_lines, " "))))%; \
  /let _columns=$[strcat(opt_l ? list_len(_lines) : "", " ", opt_w ? list_len(_words) : "", " ", opt_c ? strlen(list_join(_lines, "")) : "")]%; \
  /if (regmatch("^ *(.*[^ ]) *$", _columns)) /(tfwrite("o", {P1}))%; /endif%; \
  /return 1

;; Writes the paragraph held in the caller's list _words.
/def -i ~gtf_paragraph = \
  /if (list_len(_words)) \
    /(tfwrite("o", list_join(_words, " ")), _words := list_new())%; \
  /endif

/def -i fmt = \
  /let _words=%; \
  /(_words := list_new())%; \
  /foreach _line in gtf__lines("i")%; \
    /if (_line =~ "") \
      /~gtf_paragraph%; \
      /(tfwrite("o", ""))%; \
    /else \
      /(list_push(_words, _line))%; \
    /endif%; \
  /done%; \
  /~gtf_paragraph%; \
  /return 1

/def -i uniq = \
  /let _previous=%; \
  /let _first=1%; \
  /foreach _line in gtf__lines("i")%; \
    /if (_first | _line !~ _previous) /(tfwrite("o", _line))%; /endif%; \
    /(_previous := _line, _first := 0)%; \
  /done%; \
  /return 1

/def -i randline = \
  /let _lines=%; \
  /(_lines := gtf__input({*}))%; \
  /if (list_len(_lines)) \
    /(tfwrite("o", list_get(_lines, rand(list_len(_lines)))))%; \
  /endif

/def -i copyio = \
  /let _to=%{2-o}%; \
  /let _lines=%; \
  /(_lines := gtf__input({*}))%; \
  /~gtf_emit%; \
  /return 1

/def -i tee = \
  /let _to=%1%; \
  /let _lines=%; \
  /(_lines := gtf__lines("i"))%; \
  /~gtf_emit%; \
  /(_to := "o")%; \
  /~gtf_emit%; \
  /return 0

/def -i readfile = \
  /let _h=$[tfopen({*}, "r")]%; \
  /if (_h < 0) /return 0%; /endif%; \
  /let _to=o%; \
  /let _lines=%; \
  /(_lines := gtf__lines(_h), tfclose(_h))%; \
  /~gtf_emit%; \
  /return 0

/def -i writefile = \
  /if (!getopts("a", "")) /return 0%; /endif%; \
  /let _to=$[tfopen({*}, opt_a ? "a" : "w")]%; \
  /if (_to < 0) /return 0%; /endif%; \
  /let _lines=%; \
  /(_lines := gtf__lines("i"))%; \
  /~gtf_emit%; \
  /(tfclose(_to))
