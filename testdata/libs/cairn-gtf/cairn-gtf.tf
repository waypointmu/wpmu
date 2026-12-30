;;; cairn-gtf: WaypointMU's script library for gtfparser2, the one file a
;;; WaypointMU client loads (spec/50-cairn-boot.md, BOOT-01). It loads the
;;; neutral library (gtflib/stdlib.tf, from gtfparser2), then WaypointMU's parts
;;; for the front end, then runs the start-up steps the client supplies.
;;;
;;; The client puts both folders in the engine's library directories: every
;;; file is loaded by its name. No other library with files of the same names
;;; (tf-lib) may come before them.
;;;
;;; The front end is %gtf_front ("tui" or "gui"); without it %gtf_platform
;;; "terminal" is the tui, anything else the gui.
;;; /load -s

/load -o -q -s cairn-boot.tf
;;; /load -s end
/~cairn_boot
