/set wrapsize=70
/eval /echo wrapsize=%{wrapsize}
/set wrapspace=4
/eval /echo wrapspace=%{wrapspace}
/set hiliteattr=BCred
/eval /echo hiliteattr=%{hiliteattr}
/eval /echo visual=%{visual} isize=%{isize} matching=%{matching} more=%{more}
/eval /echo emulation=%{emulation} meta_esc=%{meta_esc} bg_output=%{bg_output}
/eval /echo has_tfcompat=$[strstr(version, "TinyFugue") >= 0]
