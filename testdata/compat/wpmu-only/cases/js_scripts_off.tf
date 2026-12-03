;;compat-server: /scripts off stops JS with Lua: a JS trigger set before no longer runs, /js does nothing, TF keeps working; /scripts on lets /js run again.
;;compat-on: go => A line for the trigger.
;;compat-on: again => Another line.
/eval /addworld fake 127.0.0.1 %{compat_port}
/connect fake
/def -i step2 = /js wpmu.triggers.add({pattern: 'line', fn: function() { wpmu.tf.eval('/echo js saw ' + wpmu.line.text()) }})%; /repeat -1 1 /step3
/def -i step3 = /send go%; /repeat -1 1 /step4
/def -i step4 = /scripts off%; /js wpmu.tf.eval('/echo js ran while off')%; /send again%; /echo tf still here%; /repeat -1 1 /step5
/def -i step5 = /scripts on%; /js wpmu.tf.eval('/echo js runs again')%; /repeat -1 1 /step6
/def -i step6 = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
