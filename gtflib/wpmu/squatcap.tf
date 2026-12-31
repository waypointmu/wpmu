;;;; wpmu squatcap: hide the game's answers to the object editor's behind-the-scenes commands.
;;;;
;;;; The object editor (and other quiet reads) on a client send commands like
;;;; `think SQUATCAP-<token>-BEGIN', `&ATTR #12=...', `think SQUATCAP-<token>-END'. When wpmu
;;;; is logged in as the same character, the game sends those answers to every connection, so
;;;; wpmu sees them too. These triggers gag the marker lines and everything between a BEGIN and
;;;; its END. If an END never comes, the gag lifts after 10 seconds. Turn it off with
;;;; `/purge gtf_squatcap*' in ~/.tfrc.

/loaded wpmu/squatcap.tf

/set gtf_squatcap_in=0

/def -i -p30000 -ag -mregexp -t'^SQUATCAP-[0-9a-f]+-BEGIN$' gtf_squatcap_begin = \
    /set gtf_squatcap_in=1%; \
    /repeat -10 1 /set gtf_squatcap_in=0

/def -i -p30000 -ag -mregexp -t'^SQUATCAP-[0-9a-f]+-END$' gtf_squatcap_end = \
    /set gtf_squatcap_in=0

/def -i -p29999 -ag -mregexp -t'^SQUATCAP-[0-9a-f]+-' gtf_squatcap_line

/def -i -p29998 -ag -E(gtf_squatcap_in) -t'*' gtf_squatcap_inside
