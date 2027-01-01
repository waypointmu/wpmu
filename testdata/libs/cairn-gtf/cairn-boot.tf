;;; cairn-boot: WaypointMU's start-up (spec 50, BOOT-02 to BOOT-10), run by
;;; cairn-gtf.tf. The libraries are loaded first; then the steps run. A step
;;; the client does not supply is passed over, and nothing is printed.
;;;
;;; What the client supplies (commands and functions, or macros standing in;
;;; spec 50, "Host interface"):
;;;   /wpstate load               saved state into %wpstate_*
;;;   lib_missing()               ids of missing libraries not declined
;;;   /lib offer -c<macro> <id>...   asks about them, then calls <macro>
;;;                               whatever the outcome
;;;   /wpmu_boot worlds|startup|restore|done    saved worlds, the person's
;;;                               startup files, the session, then the end of
;;;                               start-up, which raises GTF_BOOT_DONE
;;;   /ext activate-enabled       enabled extensions and modules
;;;   lib_check_due()             0 if the registry was asked today
;;;   /lib check -c<macro>        calls <macro> with the ids that have updates
;;;   lib_autoupdate(id)          "on", "ask" or anything else for never
;;;   /lib update <id>            /lib update -a <id>...  asks first
;;; A client calls a -c macro in the lane that asked.
;;; A client that runs its own start-up, or loads cairn-gtf.tf from inside it,
;;; sets cairn_boot_stage=app first: the libraries and the front end's parts
;;; are loaded and no step is run.
;;; A front end may define wpmu_front_boot (BOOT-05).
;;; /load -s

/load -o -q base.tf

;; The neutral library, WaypointMU's parts, then the front end's own.
/load -o -q stdlib.tf
;; stdlib.tf leaves the status line blank; fill it with underscores, as WaypointMU always has.
;; The person's files load later and can set another %status_pad.
/if (status_pad =~ " ") /set status_pad=_%; /endif
/load -o -q cairn-names.tf
/load -o -q cairn-connect.tf
/load -o -q cairn-worlds.tf
/load -o -q charset.tf
/if (gtf_front =~ "tui" | (gtf_front =~ "" & gtf_platform =~ "terminal")) \
  /load -o -q cairn-tui.tf%; \
/else /load -o -q cairn-gui.tf%; \
/endif

;; /~cairn_boot_step <command> <argument>: a step the host may not have.
/def -i ~cairn_boot_step = \
  /if (gtf__command({1})) /%{1} %{2}%; /endif

;; The stages up to the question about missing libraries; ~cairnrt_boot_rest
;; goes on from there.
/def -i ~cairn_boot = \
  /if (cairn_boot_stage !~ "") /return 0%; /endif%; \
  /set cairn_boot_stage=started%; \
  /~cairn_boot_step wpstate load%; \
  /let _missing=%; \
  /if (gtf__function("lib_missing") & gtf__command("lib")) \
    /(_missing := lib_missing())%; \
  /endif%; \
  /if (_missing !~ "") /lib offer -c~cairnrt_boot_rest %{_missing}%; \
  /else /~cairnrt_boot_rest%; \
  /endif

;; The rest of start-up, once the missing libraries are settled.
/def -i ~cairnrt_boot_rest = \
  /if (cairn_boot_stage !~ "started") /return 0%; /endif%; \
  /set cairn_boot_stage=done%; \
  /if (gtf__defined("wpmu_front_boot")) /wpmu_front_boot%; /endif%; \
  /~cairn_boot_step wpmu_boot worlds%; \
  /~cairn_boot_step wpmu_boot startup%; \
  /if (gtf__defined("~cairn_front_late")) /~cairn_front_late%; /endif%; \
  /~cairn_boot_step ext activate-enabled%; \
  /~cairn_boot_step wpmu_boot restore%; \
  /~cairn_boot_step wpmu_boot done%; \
  /if (gtf__command("lib") & (!gtf__function("lib_check_due") | lib_check_due())) \
    /lib check -c~cairnrt_boot_checked%; \
  /endif

;;; Library updates (BOOT-10). The host asks, and remembers a refusal.
;; /~cairnrt_boot_checked <id>...: the libraries with a new version.
/def -i ~cairnrt_boot_checked = \
  /let _ask=%; \
  /foreach _id in words({*})%; \
    /let _wanted=$[lib_autoupdate(_id)]%; \
    /if (_wanted =~ "on") /lib update %{_id}%; \
    /elseif (_wanted =~ "ask") /let _ask=$[strcat(_ask, _ask =~ "" ? "" : " ", _id)]%; \
    /endif%; \
  /done%; \
  /if (_ask !~ "") /lib update -a %{_ask}%; /endif
