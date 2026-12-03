;;compat-server: /set mxp=off: a game offering MXP (option 91) is refused and its markup reaches triggers as text.
;;compat-offer: 91
;;compat-send: \e[1z<b>bold</b> <send href="look">look</send>
/set mxp=off
/def -i -t'*' -p1 -F seen = /echo line: %{*}
/eval /addworld fake 127.0.0.1 %{compat_port}
/connect fake
/def -i compat_finish = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.6 1 /compat_finish
