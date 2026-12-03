;;compat-server: %wpmu_front is "tui" in wpmu, set before any startup file and read-only (a /set or /unset is undone); Lua and JS see it as wpmu.front. A block guarded by it runs here and is skipped by stock TinyFugue.
/eval /echo front=%{wpmu_front}
/if (wpmu_front =~ "tui") /echo the tui block runs%; /endif
/if (wpmu_front =~ "gui") /echo the gui block runs%; /endif
/eval /addworld fake 127.0.0.1 %{compat_port}
/connect fake
/def -i step2 = /lua wpmu.tf('/echo lua front=' .. tostring(wpmu.front))%; /js wpmu.tf.eval('/echo js front=' + wpmu.front)%; /set wpmu_front=gui%; /repeat -0.6 1 /step3
/def -i step3 = /echo after set=%{wpmu_front}%; /unset wpmu_front%; /repeat -0.6 1 /step4
/def -i step4 = /echo after unset=%{wpmu_front}%; /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
