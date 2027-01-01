;;; relog: put recalled lines in a log file, then keep logging (HIS-01).
;;; /load -s

/load -o -q base.tf
/def -i ~gtf_relog_lines = \
  /let _lines=%; \
  /(_lines := gtf__lines("i"))%; \
  /~gtf_emit

/def -i relog = \
  /let _path=%1%; \
  /let _to=$[tfopen(_path, "a")]%; \
  /if (_to < 0) /return 0%; /endif%; \
  /(file_private(filename(_path)))%; \
  /echo -e %% Recalling to log file %{_path}%; \
  /@recall %-1 %| /~gtf_relog_lines%; \
  /(tfclose(_to))%; \
  /@log %{_path}
