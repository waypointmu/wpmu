/eval /echo before=%{status_fields}
/status_add -A foo:5
/eval /echo after=%{status_fields}
/status_rm foo
/eval /echo removed=%{status_fields}
/status_defaults
/eval /echo defaults=%{status_fields}
