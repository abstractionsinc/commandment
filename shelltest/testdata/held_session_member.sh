trap '' HUP INT TERM
exec 9<>@SHELLTEST_FIFO@
printf ready > @SHELLTEST_READY@
IFS= read -r line <&9
printf escaped > @SHELLTEST_ESCAPED@
exit 97
