;;compat-server: /scripts off -w stops that world's Lua only: TF triggers keep firing, Lua handlers do not; /scripts on lets /lua start a fresh state.
;;compat-on: one => line one
;;compat-on: two => line two
;;compat-on: three => line three
/eval /addworld fake 127.0.0.1 %{compat_port}
/def -i -t'line *' tf_line = /echo tf saw %{*}
/connect fake
/def -i step2 = /lua wpmu.on('line', function(l) wpmu.tf('/echo lua saw ' .. l.text) end)%; /send one%; /repeat -0.5 1 /step3
/def -i step3 = /scripts off -w fake%; /send two%; /repeat -0.5 1 /step4
/def -i step4 = /scripts on -w fake%; /lua wpmu.on('line', function(l) wpmu.tf('/echo fresh lua saw ' .. l.text) end)%; /send three%; /repeat -0.5 1 /step5
/def -i step5 = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
