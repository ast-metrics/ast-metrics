# Terminal half of the README demo. Run through `make demo` (see Makefile).
Output build/demo-cli.mp4

Set FontSize 20
Set Width 1280
Set Height 860
Set Theme "Catppuccin Mocha"
Set Shell "bash"
Set Padding 24
Set TypingSpeed 35ms

Hide
Type "cd $DEMO_DIR && export PATH=$DEMO_BIN:$PATH && export PS1='\[\e[1;32m\]$ \[\e[0m\]' && clear"
Enter
Sleep 500ms
Show

Sleep 200ms
Type "ast-metrics analyze --report-html=report ."
Sleep 400ms
Enter
Sleep 7s
