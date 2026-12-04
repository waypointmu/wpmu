;;;; cairn-connect.tf: short names for /connect's relay options.
;;;;
;;;; A relay is another WaypointMU engine this client is attached to (a `wpmu --headless`, or any
;;;; wpmu with its squatter on). /connect -r opens a world on a relay, /connect -L on this computer
;;;; whatever new worlds open on by default; /help connect describes both.
;;;;
;;;;   /rconnect [relay] host port     the same as /connect -r [relay] host port
;;;;   /lconnect host port             the same as /connect -L host port
;;;;
;;;; Loaded by stdlib.wpmu.tf after tf-lib's stdlib.tf and before your startup files, so you can
;;;; redefine either there.

/loaded cairn-connect.tf

/def lconnect = /connect -L %*
/def rconnect = /connect -r %*
