;;;; stdlib.wpmu-tui.tf: wpmu's entry point (the terminal front end, %wpmu_front tui).
;;;;
;;;; wpmu loads this file first, before any other TF file. It loads the start-up both clients share
;;;; (stdlib.wpmu.tf), says what the terminal adds once tf-lib is loaded, and starts the boot.
;;;; %wpmu_cairn is the folder this file is in.

/loaded stdlib.wpmu-tui.tf

/eval /load -q %{wpmu_cairn}/stdlib.wpmu.tf

;;; Step 4 for the terminal: the panel keys (^O and the ^X family to /winnav, ^X e to /emoji pick).
;;; They load after tf-lib's kbbind.tf and before your startup files, so your /bind lines win.
/def -i wpmu_front_boot = \
    /load -q %{wpmu_cairn}/cairn-kbbind.tf

/wpmu_boot_start
