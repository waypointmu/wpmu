;;; kbregion: mark a region of the input line, cut, copy and paste it.
;;; /load -s

/load -o -q base.tf
/load -o -q kbfunc.tf

/set _kb_mark=0

;; The offsets of the mark and the cursor, lower first.
/def -i gtf__region = \
  /let _mark=$[_kb_mark > kblen() ? kblen() : _kb_mark + 0]%; \
  /return _mark < kbpoint() ? list_new(_mark, kbpoint()) : list_new(kbpoint(), _mark)

/def -i kb_set_mark = /set _kb_mark=$[kbpoint()]

/def -i kb_exchange_point_and_mark = \
  /let _point=$[kbpoint()]%; \
  /(gtf__goto(_kb_mark > kblen() ? kblen() : _kb_mark + 0))%; \
  /set _kb_mark=%{_point}

/def -i kb_copy_region = \
  /let _ends=%; \
  /(_ends := gtf__region(), \
    gtf_kb_paste := gtf__between(list_get(_ends, 0), list_get(_ends, 1)))

/def -i kb_cut_region = \
  /let _ends=%; \
  /(_ends := gtf__region())%; \
  /kb_copy_region%; \
  /(gtf__splice(list_get(_ends, 0), list_get(_ends, 1), ""))

/def -i kb_paste_buffer = /(gtf__splice(kbpoint(), kbpoint(), gtf_kb_paste))

/def -i ~gtf_attach_kbregion = \
  /if (gtf__keylevel() !~ "full") /return 0%; /endif%; \
  /~bind_if_not_bound ^X@ /kb_set_mark%; \
  /~bind_if_not_bound ^Xx /kb_cut_region%; \
  /~bind_if_not_bound ^X< /kb_copy_region%; \
  /~bind_if_not_bound ^X> /kb_paste_buffer%; \
  /~bind_if_not_bound ^X^X /kb_exchange_point_and_mark
/~gtf_on_keyboard ~gtf_attach_kbregion
