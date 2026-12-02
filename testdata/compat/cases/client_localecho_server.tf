;;compat-server: /localecho against a game that agrees to every ECHO request; the server's log of what it received is appended to the output.
/def -i state = /localecho%; /echo %{1} localecho returned %?
/eval /addworld fake 127.0.0.1 %{compat_port}
/connect fake
/def -i step2 = /state connected%; /localecho off%; /state after-off-request%; /repeat -0.5 1 /step3
/def -i step3 = /state after-off-answer%; /localecho on%; /state after-on-request%; /repeat -0.5 1 /step4
/def -i step4 = /state after-on-answer%; /test tfclose(_o)%; /dc fake%; /quit -y
/repeat -0.5 1 /step2
