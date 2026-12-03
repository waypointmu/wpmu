;;compat-server: a runaway Lua line handler is interrupted at script_deadline; the TF trigger on the same line still fires and Lua keeps working for the next line.
;;compat-on: go => first line|second line
/set script_deadline=300
/eval /addworld fake 127.0.0.1 %{compat_port}
/def -i -t'* line' tf_line = /echo tf saw %{*}
/connect fake
/def -i step2 = /lua wpmu.on('line', function(l) if l.text == 'first line' then while true do end end wpmu.tf('/echo lua saw ' .. l.text) end)%; /send go%; /repeat -2 1 /step3
/def -i step3 = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
