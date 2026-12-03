;;;; stdlib.wpmu-gui.tf: the WaypointMU Client's entry point (the window, %wpmu_front gui).
;;;;
;;;; The Client loads this file first, before any other TF file. It loads the start-up both clients
;;;; share (stdlib.wpmu.tf) and starts the boot. %wpmu_cairn is the folder this file is in.
;;;;
;;;; No key bindings here: the window has its own menus and shortcuts, its own emoji picker and its
;;;; own panel focus, so TF bindings of ^O or ^X would only shadow them in the input bar. Your own
;;;; /bind and /def -b lines still work there.

/loaded stdlib.wpmu-gui.tf

/eval /load -q %{wpmu_cairn}/stdlib.wpmu.tf

;;; Step 4 for the window: nothing yet. Define wpmu_front_boot here when the Client gains TF-level
;;; parts of its own.

/wpmu_boot_start
