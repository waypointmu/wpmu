;;compat-server: TF then Lua on one game line (decision C14): TF triggers fire first, Lua sees TF's gag as line.gagged, a Lua gag hides a line TF let through, a Lua replace is what is displayed.
;;compat-on: go => The orc attacks.|A secret note.|Lua hides this one.|Lua rewrites this one.
/eval /addworld fake 127.0.0.1 %{compat_port}
/def -i -t'*orc*' tf_orc = /echo tf saw %{*}
/def -i -ag -t'*secret*' tf_gag = /echo tf gagged %{*}
/connect fake
/def -i step2 = /lua wpmu.on('line', function(l) wpmu.tf('/echo lua saw ' .. l.text .. ' gagged=' .. tostring(l.gagged)) if l.text:find('hides') then return {gag = true} end if l.text:find('rewrites') then return {spans = {{s = 'REWRITTEN BY LUA'}}} end end)%; /send go%; /repeat -0.5 1 /step3
/def -i step3 = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
