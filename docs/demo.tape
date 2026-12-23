Output docs/demo.gif

Set Shell "bash"
Set FontSize 15
Set Width 1200
Set Height 680
Set Framerate 24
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

# Showcase Arc-en-Ciel (prism half-block bars) -> Screenshot.
Screenshot docs/screenshot.png
Sleep 1.5s

# Cycle through Bebop (Braille waves), Cava (stereo mirror), Hyperspace, Driver's High.
Type "v"
Sleep 2.5s
Type "v"
Sleep 2.5s
Type "v"
Sleep 2s
Type "v"
Sleep 2.5s

# Open per-mode live visualizer config ('c') and preview, then revert.
Type "c"
Sleep 2s
Escape
Sleep 1s

# Show keyboard shortcuts overlay ('?').
Type "?"
Sleep 2s
Escape
Sleep 1s

# Quit cleanly.
Type "q"
Sleep 500ms
