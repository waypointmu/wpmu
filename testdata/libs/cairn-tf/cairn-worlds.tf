;;;; cairn-worlds.tf: /addworld and /listworlds open the client's world windows.
;;;;
;;;;   /addworld              typed with no arguments: the form for a new world (wpmu) or the World
;;;;                          manager on a new world (the WaypointMU Client)
;;;;   /listworlds -g         the world manager (wpmu's text one, the Client's World manager)
;;;;   /listworlds            typed with no arguments in the Client: its World manager
;;;;
;;;; With any other arguments, and whenever a script runs them (a macro, a trigger, a hook, a key
;;;; binding, $(...)), both are TinyFugue's commands, unchanged: /@addworld and /@listworlds. So
;;;; scripts that call /addworld or read /listworlds keep working. wpmu_typed() says whether the
;;;; macro was run by a line the user typed; wpmu_dialog(name) opens a window by name and is 0 when it
;;;; cannot (no visual screen, a window too small), so /addworld then does what TF's does, as before.
;;;; %wpmu_dialogs lists the windows wpmu_dialog() opens; a client without them (older than this
;;;; library) has none, and this file then leaves TF's commands alone.
;;;;
;;;; Loaded by stdlib.wpmu.tf after tf-lib's stdlib.tf, so these replace stdlib's /addworld, and
;;;; before your startup files, so a /def addworld or /def listworlds of your own there wins.

/loaded cairn-worlds.tf

/if ( wpmu_dialogs =~ "" ) /exit%; /endif

;;; Quietly: tf-lib's /addworld is replaced (a /def over it would print "Redefined macro"), and a
;;; macro named /listworlds would print that it "conflicts with the builtin command".
/if ( ismacro("addworld") ) /undef addworld%; /endif
/if ( ismacro("listworlds") ) /undef listworlds%; /endif
/def -i -ag -hCONFLICT ~gag_conflict

/def -i addworld = \
    /if ( {#} == 0 & wpmu_typed() & wpmu_dialog("worlds-add") ) \
        /return 1%; \
    /endif%; \
    /@addworld %*

/def -i listworlds = \
    /if ( {*} =~ "-g" ) \
        /return wpmu_dialog("worlds")%; \
    /elseif ( {#} == 0 & wpmu_front =~ "gui" & wpmu_typed() & wpmu_dialog("worlds") ) \
        /return 1%; \
    /endif%; \
    /@listworlds %*

/undef ~gag_conflict
