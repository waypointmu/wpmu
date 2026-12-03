;;compat-server: Lua aliases run at the send boundary after TF (decision C14): an alias consumes the line and sends its own; a line no alias matches reaches the game unchanged; a TF /command never reaches the Lua aliases. The server logs every line it received.
;;compat-recvlog
/eval /addworld fake 127.0.0.1 %{compat_port}
/connect fake
/def -i step2 = /lua wpmu.alias{match = '^kk (.+)$', regex = true, fn = function(m) wpmu.send('kill ' .. m[1]) end}%; /send kk orc%; /send look%; /echo still TF%; /repeat -0.5 1 /step3
/def -i step3 = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
