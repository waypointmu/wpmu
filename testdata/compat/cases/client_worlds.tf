/def capl = /%* %| /while (tfread(l) >= 0) /echo [%l]%; /done
/addworld -Ttiny alpha host.invalid 4201
/addworld beta host2.invalid 4202
/capl listworlds
/unworld beta
/capl listworlds
/eval /echo world_count=$[strlen(world_info())]
