;;compat-server: a game without MXP or Pueblo sends text that looks like markup; it must reach triggers and the screen unchanged.
;;compat-send: <b>bold</b> &amp; <send href="x">y</send> &hp;
;;compat-send: \e[1z<!ENTITY hp 42> secure-looking line
;;compat-send: \e[31mred\e[0m plain
/def -i -t'*' -p1 -F seen = /echo line: %{*}
/eval /addworld fake 127.0.0.1 %{compat_port}
/connect fake
/def -i compat_finish = /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.6 1 /compat_finish
