;;; cairn-gui: the parts of a graphical, web or mobile client. The keyboard
;;; style is its own, applied again if the person's files chose another.
;;; cairn-boot.tf loads it.
;;; /load -s

/load -o -q cairn-kbstyle.tf
/def -i ~cairn_front_late = /cairn__restyle
