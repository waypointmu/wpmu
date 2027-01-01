;;; tick: a repeating countdown with a warning (spec 42, MOV-2x).
;;; _tick_pid1 is the warning's process, _tick_pid2 the tick's.
;;; /load -s

/load -o -q base.tf

/if (ticksize =~ "") /set ticksize=75%; /endif
/if (next_tick =~ "") /set next_tick=0%; /endif

/def -i tickoff = \
  /foreach _pid in list_new(_tick_pid1, _tick_pid2)%; \
    /if (_pid > 0) /kill %{_pid}%; /endif%; \
  /done%; \
  /set _tick_pid1=0%; \
  /set _tick_pid2=0%; \
  /set next_tick=0%; \
  /return 0

/def -i tickon = \
  /tickoff%; \
  /~gtf_tick_start

/def -i tickset = /tickon

/def -i ~gtf_tick_start = \
  /set next_tick=$[time() + ticksize]%; \
  /if (ticksize > 10) \
    /repeat -$[ticksize - 10] 1 /~gtfrt_tick_warning%; \
    /set _tick_pid1=%?%; \
  /endif%; \
  /repeat -%{ticksize} 1 /~gtfrt_tick_due%; \
  /set _tick_pid2=%?

/def -i ~gtfrt_tick_warning = \
  /set _tick_pid1=0%; \
  /tick_warn

/def -i ~gtfrt_tick_due = \
  /set _tick_pid2=0%; \
  /tick_action%; \
  /~gtf_tick_start

/def -i ticksize = /set ticksize=%1

/def -i tick = \
  /if (next_tick) /echo -e %% $[trunc(next_tick - time() + 0.5)] seconds until tick%; \
  /else /echo -e %% Tick counter is not running.%; \
  /endif

/def -i ~gtf_default_tick_warn = /echo -e %% Next tick in 10 seconds.
/~gtf_default tick_warn
/def -i ~gtf_default_tick_action = /echo -e %% TICK
/~gtf_default tick_action
