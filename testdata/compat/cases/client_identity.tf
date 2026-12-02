/eval /echo name=$[substr(version, 0, strstr(version, " version"))]
/eval /echo compat=$[substr(version, strstr(version, ", compatible"))]
