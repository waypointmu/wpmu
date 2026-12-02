/def capl = /%* %| /while (tfread(l) >= 0) /echo [%l]%; /done
/eval /echo kecho=%{kecho} mecho=%{mecho} qecho=%{qecho}
/set kecho=on
/eval /echo kecho=%{kecho}
/set kecho=off
/eval /echo kecho=%{kecho}
/capl localecho
/capl localecho on
