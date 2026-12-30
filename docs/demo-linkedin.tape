Output docs/demo-linkedin.mp4

Set Shell "bash"
Set FontSize 16
Set Width 1280
Set Height 720
Set Framerate 30
Set Padding 16
Set Theme "TokyoNight"
Set TypingSpeed 55ms

Env CIEL_CONFIG_PATH "/tmp/ciel-demo/config.toml"
Env CIEL_DB_PATH "/tmp/ciel-demo/library.db"

Hide
Type "./bin/ciel --scan"
Enter
Sleep 2s
Show

# 1. Start playing (hook: clean 2-column player + Arc-en-Ciel 3D wireframe city)
Enter
Sleep 2.5s

# 2. Switch themes with swatch previews (land on catppuccin - crisp dark palette)
Type "t"
Sleep 800ms
Down
Sleep 700ms
Enter
Sleep 1.2s

# 3. Open 10-band EQ & reveal auto-hiding preset list ('p')
Type "e"
Sleep 700ms
Type "p"
Sleep 1.2s
Down
Sleep 600ms
Escape
Sleep 600ms

# 4. Open Visualizer Studio v1 ('W'), browse tabs & shader/layers
Type "W"
Sleep 1.5s
Tab
Sleep 1.2s
Tab
Sleep 1.2s
Tab
Sleep 1.0s
Type "r"
Sleep 1.2s
Escape
Sleep 600ms

# 5. Fullscreen visualizer ('V') closing shot
Type "V"
Sleep 2.2s
Type "v"
Sleep 1.8s
Type "v"
Sleep 2.5s
