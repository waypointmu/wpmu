;;; stack-q: stacks and queues kept as words in a variable (spec 31, ACT-0x).
;;; The variable stays a string: scripts read it.
;;; /load -s

/load -o -q base.tf

/def -i push = \
  /if (!gtf__varname({2-stack})) /return 0%; /endif%; \
  /eval /@test %%{2-stack} := strcat({1}, " ", %%{2-stack})
/def -i enqueue = \
  /if (!gtf__varname({2-queue})) /return 0%; /endif%; \
  /eval /@test %%{2-queue} := strcat(%%{2-queue}, " ", {1})

;; Removes and returns the first word of the named variable. No locals, so a
;; variable of any name can be used. The match stops at the second word, so a
;; long list is not read through; a trailing blank is trimmed when there is one.
/def -i ~gtf_take = \
  /eval /result !regmatch("^ *([^ ]+) *", %1) ? "" : strcat({P1}, substr(%1 := {PR}, 0, 0), \
    strlen(%1) & substr(%1, strlen(%1) - 1) =~ " " & regmatch("^.*[^ ]", %1) ? substr(%1 := {P0}, 0, 0) : "")

/def -i pop = \
  /if (!gtf__varname({1-stack})) /return 0%; /endif%; \
  /~gtf_take %{1-stack}
/def -i dequeue = \
  /if (!gtf__varname({1-queue})) /return 0%; /endif%; \
  /~gtf_take %{1-queue}
