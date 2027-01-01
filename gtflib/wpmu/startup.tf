;;;; wpmu startup: what wpmu does once your personal config (~/.tfrc) has been loaded.
;;;; (Written in the language on purpose: it is wpmu's own library, not part of the TinyFugue
;;;; library files wpmu bundles. To change or turn off a step, redefine or /undef the macro
;;;; in your ~/.tfrc, which has already run by the time wpmu calls it.)
;;;;
;;;; wpmu calls /gtf_startup once, after the personal config, unless it was started with -f.

/loaded wpmu/startup.tf

;; The status line is filled with underscores, as in wpmu 0.4 and TinyFugue: gtflib's stdlib.tf
;; blanks it. This runs before the personal config, which can set another %status_pad.
/set status_pad=_

;; Load the world definitions file (the WORLDFILE macro: ~/tiny.world by default) so worlds saved
;; with /saveworld are there without a /loadworld line in the config. It runs after the config, so
;; worlds the config defines come first and still win the "connect to the first world" rule.
;; wpmu passes 0 when the file does not exist yet (a fresh install), so tfopen does not complain about it.
;; Turn it off with `/undef gtf_startup' in ~/.tfrc.
/def -i gtf_startup = \
    /let _wf=$[worldfile()]%; \
    /if ( _wf !~ "" & {1} !~ "0" ) \
        /let _fd=$[tfopen(_wf, "r")]%; \
        /if ( _fd >= 0 ) \
            /test tfclose(_fd)%; \
            /loadworld%; \
        /endif%; \
    /endif
