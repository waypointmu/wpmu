;;; activity_status2: activity_status with one-column read, insert and log
;;; fields, leaving more room for the worlds (spec 31, ACT-2x).
;;; /require activity_status2.tf

/require -q activity_status.tf

/set status_int_read=nread() ? "R" : ""
/set status_var_insert=insert ? "" : "O"
/set status_int_log=nlog() ? "L" : ""

/status_add -c @more:8:rB :1 @world:11 :1 activity_status :1 @read:1:r insert:1:r @log:1 :1 @mail:6 :1 kbnum:4 :1 @clock:5
/update_activity
