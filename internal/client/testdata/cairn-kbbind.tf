;;;; cairn-kbbind.tf: WaypointMU's default key bindings.
;;;;
;;;; Moving between panels (waypointmu docs/design/13-ui-api.md, "Panel focus"): the world's input
;;;; and every panel form a ring. These are ordinary bindings to /winnav; rebind any of them with
;;;; /bind in your own startup file, which loads after this one. They use only keys TinyFugue's own
;;;; library leaves free, and no function keys.
;;;;
;;;; Loaded by cairn-tf (stdlib.wpmu-tui.tf) after tf-lib's stdlib.tf (TF's own kbbind.tf) and
;;;; before the user's startup files, so it takes only keys TF leaves free and the user's files win.
;;;; The program has built-in fallbacks for a few of these (Esc Esc, and ^X^X, ^Xx, ^Xw and ^O when
;;;; this file is not loaded); these bindings take those keys over when it is.
;;;;
;;;; Overlaps with TinyFugue's optional keymaps (neither is loaded by default; if you /load one
;;;; after this file, its bindings win):
;;;;   kb-emacs.tf binds ^X1 and ^X2 (/visual off and on): ^X/ and then the digit still reach
;;;;     every panel.
;;;;   kbregion.tf binds ^X^X (exchange point and mark) and ^Xx (cut the region): Esc Esc still
;;;;     goes back to the world's input.

;;; next and previous: ^Xn and ^Xp, with ^O and ^Xo (next) and ^XO (previous) as alternatives
/def -b'^Xn'     = /winnav next
/def -b'^Xp'     = /winnav prev
/def -b'^O'      = /winnav next
/def -b'^Xo'     = /winnav next
/def -b'^XO'     = /winnav prev

;;; back to the world's input
/def -b'^Xx'     = /winnav world
/def -b'^X^X'    = /winnav world

/def -b'^X0'     = /winnav close
/def -b'^X/'     = /winnav numbers
/def -b'^X?'     = /winnav numbers
/def -b'^Xf'     = /winnav focus toggle
/def -b'^Xz'     = /winnav zoom
/def -b'^Xw'     = /winnav mode
/def -b'^Xm'     = /winnav menu
/def -b'^Xt'     = /winnav tab next
/def -b'^XT'     = /winnav tab prev
/def -b'^Xa'     = /winnav attention

;;; resize the focused panel by 4 columns (rows when it is docked at the top or bottom)
/def -b'^X-'     = /winnav resize -4
/def -b'^X+'     = /winnav resize +4
/def -b'^X='     = /winnav resize +4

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
