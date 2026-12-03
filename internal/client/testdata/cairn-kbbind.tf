;;;; cairn-kbbind.tf: WaypointMU's default key bindings.
;;;;
;;;; Moving between panels (waypointmu docs/design/13-ui-api.md, "Panel focus"): the world's input
;;;; and every panel form a ring. These are ordinary bindings to /winnav; rebind any of them with
;;;; /bind in your own startup file, which loads after this one. They use only keys TinyFugue's own
;;;; library leaves free, and no function keys.
;;;;
;;;; Loaded by cairn-tf after tf-lib's stdlib.tf (TF's own kbbind.tf) and before the user's
;;;; startup files, so it takes only keys TF leaves free and the user's files win.
;;;;
;;;; TinyFugue's optional kb-emacs.tf binds ^X1 and ^X2 to /visual off and on. If you /load it
;;;; after this file, its bindings win; ^X? and the digit still reach every panel.

/def -b'^O'      = /winnav next
/def -b'^Xo'     = /winnav next
/def -b'^XO'     = /winnav prev
/def -b'^X0'     = /winnav close
/def -b'^X^X'    = /winnav world
/def -b'^X?'     = /winnav hints
/def -b'^Xf'     = /winnav focus toggle
/def -b'^Xz'     = /winnav zoom

/def -b'^X^[[A'  = /winnav up
/def -b'^X^[[B'  = /winnav down
/def -b'^X^[[C'  = /winnav right
/def -b'^X^[[D'  = /winnav left
/def -b'^X^[OA'  = /winnav up
/def -b'^X^[OB'  = /winnav down
/def -b'^X^[OC'  = /winnav right
/def -b'^X^[OD'  = /winnav left

/def -b'^X1'     = /winnav goto 1
/def -b'^X2'     = /winnav goto 2
/def -b'^X3'     = /winnav goto 3
/def -b'^X4'     = /winnav goto 4
/def -b'^X5'     = /winnav goto 5
/def -b'^X6'     = /winnav goto 6
/def -b'^X7'     = /winnav goto 7
/def -b'^X8'     = /winnav goto 8
/def -b'^X9'     = /winnav goto 9

;;; the emoji picker
/def -b'^Xe'     = /emoji pick
