;;compat-server: /reconnect (not a TinyFugue command; waypointmu lang/tf): it connects the current world again at the address it last connected to, also an unnamed world TF has forgotten, through the normal connect path (the CONNECT hook runs); a connected world is left alone.
/def -i -F -hCONNECT conn_hook = /echo CONNECT hook: %{1}
/reconnect
/reconnect nowhere
/eval /connect 127.0.0.1 %{compat_port}
/def -i step2 = /reconnect%; /dc%; /reconnect%; /repeat -1 1 /step3
/def -i step3 = /echo connected: $[is_connected()]%; /dc%; /test tfclose(_o)%; /quit -y
/repeat -0.5 1 /step2
