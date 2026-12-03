;;compat-server: JS joins the trigger dispatch after Lua (decision C14): TF triggers fire first, then Lua, then JS, and JS sees the line as Lua left it (a Lua replace). /js runs console code; wpmu.tf.eval runs a line of TF.
;;compat-on: go => The orc attacks.|Lua rewrites this one.
/eval /addworld fake 127.0.0.1 %{compat_port}
/def -i -t'*orc*' tf_orc = /echo tf saw %{*}
/connect fake
/def -i step2 = /lua wpmu.on('line', function(l) wpmu.tf('/echo lua saw ' .. l.text) if l.text:find('rewrites') then return {spans = {{s = 'REWRITTEN BY LUA'}}} end end)%; /js wpmu.triggers.add({pattern: '.', fn: function() { wpmu.tf.eval('/echo js saw ' + wpmu.line.text()) }})%; /js wpmu.tf.eval('/echo js says ' + (6 * 7))%; /repeat -2 1 /send go%; /repeat -4 1 /step3
/def -i step3 = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
