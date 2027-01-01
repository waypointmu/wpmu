;;; grep: /grep <pattern> <command...> and friends show the matching lines of
;;; a command's output. They replace the pipe filters of textutil.tf.
;;; /load -s

/load -o -q base.tf

/def -i _fgrep = /_grep strstr(_line, _pattern) >= 0
/def -i _egrep = /_grep regmatch(_pattern, _line)

/def -i ~gtf_greps = \
  /foreach _name,_filter in map_new("grep","/_grep _line =/ _pattern", "fgrep","/_fgrep", "egrep","/_egrep")%; \
    /def -i %{_name} = \
      /let _pattern=%%1%%; \
      /eval -s0 %%-1 %%| %{_filter}%; \
  /done
/~gtf_greps
/undef ~gtf_greps
