;;compat-server: /watchdog and /watchname gag lines a game repeats (tf's is_watchdog / is_watchname, run after the triggers), and /limit -a keeps the lines that have display attributes (the red one) instead of hiding every line.
;;compat-send: spam line
;;compat-send: spam line
;;compat-send: spam line
;;compat-send: spam line
;;compat-send: \e[31mred line\e[0m
;;compat-send: Bob says a
;;compat-send: Bob says b
;;compat-send: Bob says c
;;compat-send: Bob says d
/watchdog 2 5
/watchname 3 5
/def -i -t'*' -p1 -F seen = /echo line: %{*}
/eval /addworld fake 127.0.0.1 %{compat_port}
/connect fake
/def -i step2 = \
    /echo -- history%; \
    /recall -wfake -mregexp 20 ^(spam|red|Bob) %| /while (tfread(l) >= 0) /echo [%l]%; /done%; \
    /echo -- watchname gag%; \
    /list -s -msimple -t'{Bob}*' %| /while (tfread(l) >= 0) /echo [%l]%; /done%; \
    /echo -- limit -a%; \
    /limit -a%; /echo limit -a returned %?%; \
    /unlimit%; \
    /limit -mglob nomatch*%; /echo limit nomatch returned %?%; \
    /unlimit%; \
    /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.6 1 /step2
