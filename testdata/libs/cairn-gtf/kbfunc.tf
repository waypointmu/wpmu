;;; kbfunc: the editing commands behind the keys (spec 20-keys, SKY-4x to 6x).
;;; Offsets are bytes; text is taken between offsets, so any alphabet works.
;;; Loaded when a key or script first calls one of the commands.
;;; /load -s

/load -o -q base.tf
/load -o -q io.tf

/set gtf_kb_loading=1

;; The count typed before a key.
/def -i gtf__times = /return kbnum =~ "" | kbnum == 0 ? 1 : kbnum + 0

;; Moves only when there is somewhere to go, so no bell for standing still.
/def -i gtf__goto = \
  /if ({1} != kbpoint()) /(kbgoto({1}))%; /endif

;; The input between two offsets.
/def -i gtf__between = \
  /let _point=$[kbpoint()]%; \
  /let _tail=%; \
  /let _after=%; \
  /(gtf__goto({1}), _tail := kbtail(), \
    gtf__goto({2}), _after := kbtail(), \
    gtf__goto(_point))%; \
  /return substr(_tail, 0, strlen(_tail) - strlen(_after))

;; Puts text in place of what is between two offsets, inserting whatever
;; %insert is. A count typed before the key has been used by then: it is
;; cleared, so that the text goes in once.
/def -i gtf__splice = \
  /if (kbnum !~ "") /set kbnum=%; /endif%; \
  /let _insert=%{insert}%; \
  /set insert=on%; \
  /(gtf__goto({1}))%; \
  /if ({2} != {1}) /(kbdel({2}))%; /endif%; \
  /(input({3}))%; \
  /set insert=%{_insert}

;;; /dokey_*: the movements and deletions. /dokey runs these by name, so they
;;; use the input functions, not /dokey.
/def -i dokey_bspc = /(kbdel(kbcharback(gtf__times())))
/def -i dokey_dch = /(kbdel(kbcharfwd(gtf__times())))
/def -i dokey_bword = \
  /if (regmatch("[^ \\t]*[ \\t]*$", kbhead())) /(kbdel(kbcharback(strlen({P0}))))%; /endif
/def -i dokey_dword = /kb_kill_word
/def -i dokey_deol = /(kbdel(kblen()))
/def -i dokey_dline = /(gtf__splice(0, kblen(), ""))
/def -i dokey_home = /(kbgoto(0))
/def -i dokey_end = /(kbgoto(kblen()))
/def -i dokey_left = /(kbgoto(kbcharback(gtf__times())))
/def -i dokey_right = /(kbgoto(kbcharfwd(gtf__times())))
/def -i dokey_wleft = /result kbgoto(gtf__word_offset(-gtf__times()))
/def -i dokey_wright = /result kbgoto(gtf__word_offset(gtf__times()))
/def -i dokey_up = /(kbgoto(kbpoint() - gtf__times() * gtf__width()))
/def -i dokey_down = /(kbgoto(kbpoint() + gtf__times() * gtf__width()))

/def -i gtf__width = /return wrapsize > 0 ? wrapsize + 0 : columns()

;; The offset so many words away, backwards when negative.
/def -i gtf__word_offset = \
  /let _n=$[{1}]%; \
  /let _at=$[kbpoint()]%; \
  /while (_n > 0) /(_at := kbwordright(_at), --_n)%; /done%; \
  /while (_n < 0) /(_at := kbwordleft(_at), ++_n)%; /done%; \
  /return _at

;; Tab pages when output is paused at "More", and otherwise completes the word
;; at the cursor where completion is on; where it is not, it only pages.
/def -i kb_tab = /if (morepaused() | !gtf__completing()) /dokey_page%; /else /complete%; /endif

;;; Scrolling.
/def -i dokey_page = /(morescroll(gtf__times() * winlines()))
/def -i dokey_pageback = /(morescroll(-gtf__times() * winlines()))
/def -i dokey_pgdn = /dokey_page
/def -i dokey_pgup = /dokey_pageback
/def -i dokey_hpage = /(morescroll(gtf__times() * (winlines() / 2)))
/def -i dokey_hpageback = /(morescroll(-gtf__times() * (winlines() / 2)))
/def -i dokey_line = /(morescroll(gtf__times()))
/def -i dokey_lineback = /(morescroll(-gtf__times()))
/def -i dokey_socketf = /@fg -c$[gtf__times()]
/def -i dokey_socketb = /@fg -c$[-gtf__times()]

;; /kb_world <n>: to the n-th connected world, as /listsockets has them.
/def -i kb_world = /listsockets -s %| /~gtf_nth_world %{1}
/def -i ~gtf_nth_world = \
  /let _worlds=%; \
  /(_worlds := gtf__lines("i"))%; \
  /if ({1} < 1 | {1} > list_len(_worlds)) \
    /@beep 1%; \
    /return 0%; \
  /endif%; \
  /@fg $[list_get(_worlds, {1} - 1)]

;; The rest are the engine's own, under their names.
/def -i ~gtf_dokeys = \
  /foreach _name in words("lnext newline pause recallb recallbeg recallend recallf redraw searchb searchf flush selflush")%; \
    /def -i dokey_%{_name} = /@dokey %{_name}%; \
  /done
/~gtf_dokeys
/undef ~gtf_dokeys

;;; /kb_*
/def -i kb_backward_kill_line = /(kbdel(0))

/def -i kb_nth_word = /result gtf__word_offset({1-1})

/def -i kb_kill_word = /(kbdel(gtf__word_offset(gtf__times())))
/def -i kb_backward_kill_word = /(kbdel(gtf__word_offset(-gtf__times())))

;; /~gtf_recase <expression in _word>: for each of the next words.
/def -i ~gtf_recase = \
  /let _n=$[gtf__times()]%; \
  /let _start=0%; \
  /let _end=0%; \
  /let _word=%; \
  /while (_n > 0) \
    /(_end := kbwordright(), --_n)%; \
    /if (_end <= kbpoint()) /break%; /endif%; \
    /(_start := kbwordleft(_end))%; \
    /if (_start < kbpoint()) /(_start := kbpoint())%; /endif%; \
    /(_word := gtf__between(_start, _end))%; \
    /@test _word := %*%; \
    /(gtf__splice(_start, _end, _word))%; \
  /done

/def -i kb_capitalize_word = /~gtf_recase toupper(tolower(_word), 1)
/def -i kb_upcase_word = /~gtf_recase toupper(_word)
/def -i kb_downcase_word = /~gtf_recase tolower(_word)

;; Swaps the character before the cursor with the ones after it.
/def -i kb_transpose_chars = \
  /if (kbpoint() == 0) \
    /@beep 1%; \
    /return 0%; \
  /endif%; \
  /let _count=$[gtf__times()]%; \
  /let _end=$[kbpoint()]%; \
  /if (_end == kblen()) /(gtf__goto(kbcharback(1)))%; /endif%; \
  /let _start=$[kbcharback(1)]%; \
  /(_end := kbcharfwd(_count))%; \
  /let _text=%; \
  /(_text := gtf__between(_start, _end), \
    gtf__splice(_start, _end, strcat(substr(_text, 1), substr(_text, 0, 1))))

;; The last word of the n-th previous input line.
/def -i kb_last_argument = \
  /let _line=$(/@recall -i - -$[abs(gtf__times())])%; \
  /if (regmatch("[^ \\t]+(?=[ \\t]*$$)", _line)) \
    /(gtf__splice(kbpoint(), kbpoint(), {P0}))%; \
  /endif

/def -i kb_expand_line = /(eval(strcat("/grab ", kbhead(), kbtail())))

/def -i kb_goto_match = \
  /let _at=$[kbmatch()]%; \
  /if (_at < 0) /@beep 1%; \
  /else /(gtf__goto(_at))%; \
  /endif

/def -i kb_collapse_space = \
  /if (!regmatch("^ +", kbtail())) /return 0%; /endif%; \
  /let _end=$[kbpoint() + strlen({P0})]%; \
  /let _start=$[regmatch(" +$", kbhead()) ? kbpoint() - strlen({P0}) : kbpoint()]%; \
  /(gtf__splice(_start, _end, " "), gtf__goto(_start))

/def -i kb_toggle_limit = \
  /@limit%; \
  /if ({?}) /@unlimit%; \
  /else /@relimit%; \
  /endif

;; Up and down move within a wrapped line, and past its ends through history.
/def -i kb_up_or_recallb = \
  /if (kbpoint() < gtf__width()) /dokey_recallb%; \
  /else /(kbgoto(kbpoint() - gtf__width()))%; \
  /endif

/def -i kb_down_or_recallf = \
  /if (kbpoint() / gtf__width() >= kblen() / gtf__width()) /dokey_recallf%; \
  /else /(kbgoto(kbpoint() + gtf__width()))%; \
  /endif

/unset gtf_kb_loading
