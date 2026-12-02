/def capl = /%* %| /while (tfread(l) >= 0) /echo [%l]%; /done
/def -i -b'^X^A' kb_test = /echo bound
/capl list -i kb_test
/undef kb_test
/capl list -i kb_test
/eval /echo binding_gone=$[ismacro("kb_test") == 0]
