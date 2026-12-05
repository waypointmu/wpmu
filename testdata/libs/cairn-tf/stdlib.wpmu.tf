;;;; stdlib.wpmu.tf: WaypointMU's start-up, shared by wpmu and the WaypointMU Client.
;;;;
;;;; TF is the boot layer of both clients. The program loads only the entry point for its front end
;;;; (stdlib.wpmu-tui.tf in wpmu, stdlib.wpmu-gui.tf in the Client). The entry point loads this file,
;;;; defines /wpmu_front_boot and calls /wpmu_boot_start. From there the steps are:
;;;;
;;;;   1. (before any TF) the ledger ~/.wpmu/state.json is read into %wpstate_* variables
;;;;   2. libraries: anything missing and not declined is offered once (/lib offer); start-up waits
;;;;   3. tf-lib's stdlib.tf, when it is installed, then cairn-connect.tf (/lconnect, /rconnect) and
;;;;      cairn-worlds.tf (/addworld and /listworlds open the world windows when typed)
;;;;   4. the front end's own parts (/wpmu_front_boot)
;;;;   5. the saved world list               (/wpmu_boot worlds)
;;;;   6. your startup files                 (/wpmu_boot startup)
;;;;   7. activation: extensions, enabled modules, then the worlds that connect at start, then the
;;;;      WPMU_BOOT_DONE hook               (/wpmu_boot_finish)
;;;;   then, in the background, the daily library update check (/wpmu_lib_check)
;;;;
;;;; Your startup files run after this library, so anything here can be changed there: rebind a key,
;;;; /undef a macro, or /set a wpstate_ variable for the session (for example
;;;; /set wpstate_libdefaults_autoupdate=off). The commands this file uses (/lib, /wpask, /wpstate,
;;;; /wpmu_boot, /ext) are built into the program; /help lib describes them.
;;;;
;;;; This file prints nothing unless it has something to ask.

/loaded stdlib.wpmu.tf

;;; Step 2: offer the libraries that are missing, then go on. lib_missing() leaves out the ones
;;; the person declined (/lib decide <id> ask undoes that).
/def -i wpmu_boot_start = \
    /let _miss=$[lib_missing()]%; \
    /if ( _miss !~ "" ) \
        /lib offer -cwpmu_boot_libs %{_miss}%; \
    /else \
        /wpmu_boot_libs%; \
    /endif

;;; Steps 3 and 4. Called with the result of the offer (installed, declined, offline, ...), or none.
/def -i wpmu_boot_libs = \
    /let _tf=$[lib_dir("tf-lib")]%; \
    /if ( _tf !~ "" ) \
        /load %{_tf}/stdlib.tf%; \
    /endif%; \
    /load -q %{wpmu_cairn}/cairn-connect.tf%; \
    /load -q %{wpmu_cairn}/cairn-worlds.tf%; \
    /if ( ismacro("wpmu_front_boot") ) \
        /wpmu_front_boot%; \
    /endif%; \
    /wpmu_boot worlds%; \
    /wpmu_boot startup%; \
    /wpmu_boot_finish

;;; Step 7, after your startup files, so their /set values are in place when extensions start and
;;; worlds connect. /wpmu_boot done fires the WPMU_BOOT_DONE hook; define one to run your own code
;;; after start-up: /def -hWPMU_BOOT_DONE my_ready = /echo ready
/def -i wpmu_boot_finish = \
    /ext activate-enabled%; \
    /wpmu_boot restore%; \
    /wpmu_boot done%; \
    /wpmu_lib_check

;;; The update check: /lib check asks the registry at most once a day (lib_check_due()), in the
;;; background and silently when offline; otherwise it answers from what the last check found.
;;; Each library's preference (lib_autoupdate: ask, on or off; /lib autoupdate changes it) decides
;;; what happens to an update. A "no" skips that version until a newer one appears.
/def -i wpmu_lib_check = /lib check -cwpmu_lib_checked

/def -i wpmu_lib_checked = \
    /let _ask=%; \
    /while ( {#} ) \
        /let _au=$[lib_autoupdate({1})]%; \
        /if ( _au =~ "on" ) \
            /lib update %{1}%; \
        /elseif ( _au =~ "ask" ) \
            /let _ask=%{_ask} %{1}%; \
        /endif%; \
        /shift%; \
    /done%; \
    /if ( _ask !~ "" ) \
        /lib update -a %{_ask}%; \
    /endif
