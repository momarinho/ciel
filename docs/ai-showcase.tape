Output "/tmp/ciel-ai-demo/ai-showcase.gif"

Set Shell "bash"
Set FontSize 15
Set Width 1200
Set Height 680
Set Framerate 20
Set Padding 16
Set Theme "TokyoNight"
Set TypingSpeed 40ms

Env CIEL_CONFIG_PATH "/tmp/ciel-ai-demo/config.toml"
Env CIEL_DB_PATH "/tmp/ciel-ai-demo/library.db"

Hide
Type "./bin/ciel"
Enter
Sleep 2.5s
Show

# Move to a local synthetic WAV track (index 2: Night Drive) and play cleanly.
Down
Down
Down
Enter
Sleep 1.8s

# Switch to Cockpit layout ('o') showing RAG/INGEST coverage + TELEMETRY sparkline.
Type "o"
Sleep 2.2s
Screenshot docs/cockpit.png

# Open Hybrid RAG Search (Ctrl+F), query, and capture RRF-fused results.
Ctrl+f
Sleep 0.9s
Type "zero-cgo audio"
Enter
Sleep 1.8s
Screenshot docs/rag-search.png
Escape
Sleep 0.6s

# Open AI Copilot ('a'), ask for a grounded summary with [MM:SS] citations.
Type "a"
Sleep 0.8s
Type "summarize the zero-cgo audio tradeoff"
Enter
Sleep 1.8s
Screenshot docs/copilot-telemetry.png
Escape
Sleep 0.4s

# Quit cleanly.
Type "q"
Sleep 400ms
