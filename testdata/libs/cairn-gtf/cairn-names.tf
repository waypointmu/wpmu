;;; The names WaypointMU scripts used. The engine has only neutral ones; these
;;; keep the earlier ones working:
;;; - %wpmu_front and the platform variables, %wpmu_<name> for %gtf_<name>,
;;;   each the same variable;
;;; - the hook WPMU_BOOT_DONE, for GTF_BOOT_DONE;
;;; - wpmu_typed(), for typed();
;;; - the library's settings: each %wpmu_<name> that has a value is read ahead
;;;   of %gtf_<name> (wpmu_charset_menu, wpmu_cs_wait, wpmu_cs_re_*).
;;; /load -s

/load -o -q base.tf

;; %wpmu_dialogs is not one of them: it is the client's own list of window names.
/def -i ~cairn_old_names = \
  /foreach _name in words("front platform os terminal capabilities has_charset_menu clipboard reader keyboard own_editor")%; \
    /test var_alias(strcat("wpmu_", _name), strcat("gtf_", _name))%; \
  /done%; \
  /test hook_alias("WPMU_BOOT_DONE", "GTF_BOOT_DONE")%; \
  /if (!gtf__function("wpmu_typed")) /def -i wpmu_typed = /return typed()%; /endif
/~cairn_old_names
/undef ~cairn_old_names

/def -i -ag -h'CONFLICT' ~cairn_quiet_conflict
/def -i -ag -h'REDEF' ~cairn_quiet_redef
/def -i gtf__setting = \
  /let _value=%; \
  /eval /@test _value := wpmu_%{1}%; \
  /if (_value =~ "") /eval /@test _value := gtf_%{1}%; /endif%; \
  /result _value
/undef ~cairn_quiet_conflict
/undef ~cairn_quiet_redef
