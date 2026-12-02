/def capl = /%* %| /while (tfread(l) >= 0) /echo [%l]%; /done
/def -i -hCONNECT hk_conn = /echo connected %1
/def -i -hDISCONNECT hk_disc = /echo disconnected %1
/def -i -hSEND hk_send = /echo sending %*
/capl list -i -h hk_*
/purge -i hk_disc
/capl list -i -h hk_*
