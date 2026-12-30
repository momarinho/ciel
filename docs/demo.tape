Output docs/demo.gif

Set Shell "bash"
Set FontSize 15
Set Width 1200
Set Height 680
Set Framerate 20
Set Padding 16
Set Theme "TokyoNight"
Set TypingSpeed 60ms

Env CIEL_CONFIG_PATH "/tmp/ciel-demo/config.toml"
Env CIEL_DB_PATH "/tmp/ciel-demo/library.db"

Hide
Type "./bin/ciel --scan"
Enter
Sleep 2s
Show

# Start playing the synthetic demo track (volume muted in demo config).
Enter
Sleep 2s

# Showcase compact player with 3D Wireframe City (Arc-en-Ciel) -> Screenshot.
Screenshot docs/screenshot.png
Sleep 1.8s

# Fullscreen visualizer with minimalist now-playing HUD at bottom.
Type "V"
Sleep 2.2s

# Cycle through Bebop, Cava (stereo mirror), Hyperspace, and Driver's High.
Type "v"
Sleep 1.4s
Type "v"
Sleep 1.8s
Type "v"
Sleep 1.3s
Type "v"
Sleep 2.2s

# Return to compact view and open live visualizer config ('c') and help ('?').
Type "V"
Sleep 0.8s
Type "c"
Sleep 1.5s
Escape
Sleep 0.6s
Type "?"
Sleep 1.5s
Escape
Sleep 0.6s

# Quit cleanly (double 'q' for quit confirmation).
Type "q"
Sleep 300ms
Type "q"
Sleep 400ms
