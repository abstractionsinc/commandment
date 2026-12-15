for file in "$INPUTRC" "$HISTFILE" "$BASH_ENV"; do
    [[ -f $file && ! -L $file && ! -s $file && ${file%/*} == "$PWD" ]] || { printf 'native startup validation failed'; exit 98; }
done
[[ $TEST_ENVIRONMENT == override ]] || exit 98
printf verified > @SHELLTEST_RECORD@
source @SHELLTEST_INTEGRATION@
PS1='audit> '
@SHELLTEST_BOUNDARY@