package modals

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// SessionSnapshot captures live player state so ASK CIEL can answer
// questions about the user's current session directly without any LLM.
type SessionSnapshot struct {
	Theme         string
	Visualizer    string
	EQEnabled     bool
	EQPreset      string
	VolumePct     int
	Speed         float64
	Shuffle       bool
	Repeat        string
	Playing       string
	TotalTracks   int
	IndexedTracks int
	SidecarOnline bool
	OllamaOnline  bool
}

// ChatTurn represents one Q&A exchange inside ASK CIEL.
type ChatTurn struct {
	Question  string
	Answer    string
	Sources   []DocEntry
	ElapsedMS int
	IsPT      bool
}

var ptMarkers = []string{
	"como", "qual", "quais", "onde", "quando", "porque", "por que", "o que", "que",
	"para", "pra", "meu", "minha", "meus", "está", "estou", "tá", "usar", "uso",
	"fazer", "faço", "mudo", "mudar", "configuro", "configurar", "funciona", "sair",
	"tocar", "tocando", "atalho", "atalhos", "tema", "temas", "letra", "letras",
	"equalizador", "visualizador", "janela", "quantas", "quantos", "tem", "posso",
	"consigo", "diferença", "erro", "problema", "instalar", "atualizar", "salvar",
	"apagar", "remover", "não", "sem", "com", "sobre", "isso", "esse", "essa",
}

// Bilingual expansion tokens so Portuguese and English questions match the same doc corpus.
var bilingualSynonyms = map[string][]string{
	"atalho":          {"keys", "shortcut", "shortcuts", "keybinding"},
	"atalhos":         {"keys", "shortcut", "shortcuts", "keybinding"},
	"tecla":           {"keys", "shortcut", "keybinding"},
	"teclas":          {"keys", "shortcut", "keybinding"},
	"equalizador":     {"eq", "equalizer", "biquad", "bands", "presets"},
	"eq":              {"equalizer", "biquad", "presets", "bands"},
	"preset":          {"presets", "eq", "equalizer"},
	"presets":         {"eq", "equalizer", "power-metal"},
	"tema":            {"theme", "themes", "colors", "palette"},
	"temas":           {"theme", "themes", "colors", "palette"},
	"cor":             {"theme", "colors", "palette"},
	"cores":           {"theme", "colors", "palette"},
	"letra":           {"lyrics", "karaoke", "lrclib", "vtt", "sync"},
	"letras":          {"lyrics", "karaoke", "lrclib", "vtt", "sync"},
	"legenda":         {"lyrics", "captions", "vtt", "lrclib"},
	"legendas":        {"lyrics", "captions", "vtt", "lrclib"},
	"karaoke":         {"lyrics", "lrclib", "sync"},
	"visual":          {"visualizer", "visualizers", "studio"},
	"visualizador":    {"visualizer", "visualizers", "cava", "bebop", "rooftop"},
	"estudio":         {"studio", "custom", "layers", "shader", "share"},
	"estúdio":         {"studio", "custom", "layers", "shader", "share"},
	"shader":          {"shader", "studio", "layers", "trails"},
	"compartilhar":    {"share", "cielvis1", "code", "studio"},
	"sair":            {"quit", "confirm", "ctrl+c"},
	"fechar":          {"quit", "close", "detach"},
	"pular":           {"seek", "skip", "next", "prev"},
	"avancar":         {"seek", "skip", "step"},
	"avançar":         {"seek", "skip", "step"},
	"velocidade":      {"speed", "0.5x", "2.0x"},
	"mudo":            {"mute", "volume"},
	"volume":          {"volume", "mute", "normalize", "replaygain"},
	"normalizar":      {"normalize", "replaygain", "rms", "limiter"},
	"crossfade":       {"crossfade", "gapless"},
	"misturar":        {"shuffle", "random"},
	"aleatorio":       {"shuffle", "random"},
	"aleatório":       {"shuffle", "random"},
	"repetir":         {"repeat", "loop"},
	"playlist":        {"playlists", "m3u", "pls", "reorder"},
	"playlists":       {"playlists", "m3u", "pls", "reorder"},
	"favorita":        {"favorite", "favorites"},
	"favoritas":       {"favorites", "favorite"},
	"radio":           {"radio", "browser", "stations", "stream"},
	"rádio":           {"radio", "browser", "stations", "stream"},
	"musica":          {"music", "local", "scan", "library"},
	"música":          {"music", "local", "scan", "library"},
	"local":           {"local", "music_dirs", "scan"},
	"pasta":           {"music_dirs", "scan", "local"},
	"config":          {"settings", "config.toml", "toml"},
	"configurar":      {"settings", "config.toml", "setup"},
	"configuração":    {"settings", "config.toml", "setup"},
	"instalar":        {"setup", "cli", "flags", "makepkg"},
	"janela":          {"window", "mini", "hyprland", "resize", "640x270"},
	"pequena":         {"mini", "window", "hyprland", "640x270"},
	"mini":            {"mini", "window", "hyprland", "daemon", "pills"},
	"daemon":          {"daemon", "ipc", "socket", "ctl", "headless", "subscribe"},
	"socket":          {"ipc", "socket", "daemon", "subscribe"},
	"monitor":         {"monitor", "parec", "pipewire", "pulseaudio", "pc"},
	"sistema":         {"monitor", "parec", "pipewire", "system", "daemon"},
	"windows":         {"windows", "compatibility", "roadmap", "port", "lockfileex"},
	"mac":             {"macos", "compatibility", "roadmap", "port", "pbcopy"},
	"macos":           {"macos", "compatibility", "roadmap", "port", "pbcopy"},
	"compatibilidade": {"compatibility", "windows", "macos", "linux", "roadmap"},
	"plugin":          {"plugins", "plugin.toml", "events"},
	"plugins":         {"plugins", "plugin.toml", "events"},
	"scrobble":        {"listenbrainz", "scrobble"},
	"copilot":         {"copilot", "ai", "ollama", "deepseek", "guardrails", "citations"},
	"ia":              {"ai", "copilot", "ollama", "sidecar", "whisper"},
	"ai":              {"copilot", "ollama", "sidecar", "guardrails"},
	"podcast":         {"podcasts", "rss", "whisper", "copilot"},
	"podcasts":        {"podcasts", "rss", "whisper", "copilot"},
	"offline":         {"offline", "fallback", "sidecar", "ollama"},
	"erro":            {"offline", "fallback", "error", "troubleshoot"},
	"telemetria":      {"telemetry", "latency", "sparkline", "guardrail"},
	"indexar":         {"ingest", "index", "sse", "whisper"},
	"subsonic":        {"subsonic", "navidrome", "sync"},
	"navidrome":       {"navidrome", "subsonic", "sync"},
	"youtube":         {"youtube", "cookies", "vtt", "playlists"},
	"cookies":         {"cookies", "youtube", "firefox", "chromium"},
	"cgo":             {"zero-cgo", "pipeline", "ring", "fft", "oto"},
	"fft":             {"fft", "pipeline", "audio", "visualizer"},
}

var stopWords = map[string]bool{
	"a": true, "o": true, "e": true, "de": true, "do": true, "da": true, "dos": true, "das": true,
	"em": true, "no": true, "na": true, "nos": true, "nas": true, "um": true, "uma": true,
	"para": true, "pra": true, "por": true, "com": true, "sem": true, "que": true, "como": true,
	"qual": true, "quais": true, "onde": true, "meu": true, "minha": true, "seu": true, "sua": true,
	"the": true, "is": true, "are": true, "to": true, "of": true, "in": true, "on": true, "for": true,
	"and": true, "or": true, "how": true, "what": true, "which": true, "where": true,
	"does": true, "can": true, "i": true, "my": true, "me": true, "it": true, "this": true, "that": true,
	"about": true, "using": true, "use": true, "set": true, "get": true, "ciel": true, "sobre": true,
	"funciona": true, "faco": true, "faço": true, "uso": true, "usar": true, "posso": true, "tem": true,
	"é": true, "esta": true, "está": true, "estou": true, "tá": true, "não": true, "sim": true,
}

func looksPortuguese(q string) bool {
	ql := " " + strings.ToLower(q) + " "
	for _, m := range ptMarkers {
		if strings.Contains(ql, " "+m+" ") || strings.Contains(ql, " "+m+"?") {
			return true
		}
	}
	for _, r := range ql {
		if strings.ContainsRune("ãõçáéíóúâêô", r) {
			return true
		}
	}
	return false
}

func tokenizeQuery(q string) []string {
	repl := strings.NewReplacer(
		"?", " ", "!", " ", ".", " ", ",", " ", ":", " ", ";", " ",
		"(", " ", ")", " ", "[", " ", "]", " ", "\"", " ", "'", " ",
		"/", " ", "—", " ", "–", " ",
	)
	raw := strings.Fields(strings.ToLower(repl.Replace(q)))
	seen := make(map[string]bool)
	var out []string
	add := func(tok string) {
		if tok != "" && !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}
	for _, tok := range raw {
		if len([]rune(tok)) < 2 || stopWords[tok] {
			continue
		}
		add(tok)
		for _, syn := range bilingualSynonyms[tok] {
			add(syn)
		}
	}
	return out
}

func answerSessionQuery(q string, isPT bool, snap SessionSnapshot) (string, bool) {
	ql := strings.ToLower(q)
	asksMine := strings.Contains(ql, "my ") || strings.Contains(ql, "current") || strings.Contains(ql, "active") ||
		strings.Contains(ql, "now") || strings.Contains(ql, "meu ") || strings.Contains(ql, "minha ") ||
		strings.Contains(ql, "agora") || strings.Contains(ql, "atual") || strings.Contains(ql, "usando") ||
		strings.Contains(ql, "tocando") || strings.Contains(ql, "quantas ") || strings.Contains(ql, "how many")
	if !asksMine {
		return "", false
	}

	var parts []string
	if strings.Contains(ql, "theme") || strings.Contains(ql, "tema") {
		if isPT {
			parts = append(parts, fmt.Sprintf("Tema ativo: %s (t abre o seletor, T cicla).", snap.Theme))
		} else {
			parts = append(parts, fmt.Sprintf("Active theme: %s (t opens picker, T cycles).", snap.Theme))
		}
	}
	if strings.Contains(ql, "vis") || strings.Contains(ql, "visual") {
		if isPT {
			parts = append(parts, fmt.Sprintf("Visualizer ativo: %s (v cicla, w escolhe, c configura, V fullscreen).", snap.Visualizer))
		} else {
			parts = append(parts, fmt.Sprintf("Active visualizer: %s (v cycles, w picks, c configures, V fullscreen).", snap.Visualizer))
		}
	}
	if strings.Contains(ql, "eq") || strings.Contains(ql, "equaliz") {
		state := "OFF"
		if snap.EQEnabled {
			state = "ON (" + snap.EQPreset + ")"
		}
		if isPT {
			parts = append(parts, fmt.Sprintf("EQ atual: %s (aperte e para ajustar e p para escolher preset).", state))
		} else {
			parts = append(parts, fmt.Sprintf("Current EQ: %s (press e to edit and p to pick a preset).", state))
		}
	}
	if strings.Contains(ql, "play") || strings.Contains(ql, "tocando") || strings.Contains(ql, "track") || strings.Contains(ql, "música") || strings.Contains(ql, "musica") {
		if snap.Playing != "" {
			if isPT {
				parts = append(parts, fmt.Sprintf("Tocando agora: %s (vol %d%%, %.2gx).", snap.Playing, snap.VolumePct, snap.Speed))
			} else {
				parts = append(parts, fmt.Sprintf("Now playing: %s (vol %d%%, %.2gx).", snap.Playing, snap.VolumePct, snap.Speed))
			}
		} else if isPT {
			parts = append(parts, "Nenhuma faixa tocando agora.")
		} else {
			parts = append(parts, "No track is currently playing.")
		}
	}
	if strings.Contains(ql, "track") || strings.Contains(ql, "quantas") || strings.Contains(ql, "how many") || strings.Contains(ql, "index") || strings.Contains(ql, "library") || strings.Contains(ql, "biblioteca") {
		if isPT {
			parts = append(parts, fmt.Sprintf("Biblioteca: %d faixas (%d indexadas para o AI Copilot).", snap.TotalTracks, snap.IndexedTracks))
		} else {
			parts = append(parts, fmt.Sprintf("Library: %d tracks (%d indexed for AI Copilot).", snap.TotalTracks, snap.IndexedTracks))
		}
	}
	if strings.Contains(ql, "status") || strings.Contains(ql, "sidecar") || strings.Contains(ql, "ollama") {
		sc, ol := "offline", "offline"
		if snap.SidecarOnline {
			sc = "online"
		}
		if snap.OllamaOnline {
			ol = "online"
		}
		if isPT {
			parts = append(parts, fmt.Sprintf("Status: sidecar %s, Ollama %s, tema %s, vis %s, vol %d%%.", sc, ol, snap.Theme, snap.Visualizer, snap.VolumePct))
		} else {
			parts = append(parts, fmt.Sprintf("Status: sidecar %s, Ollama %s, theme %s, vis %s, vol %d%%.", sc, ol, snap.Theme, snap.Visualizer, snap.VolumePct))
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, " "), true
}

func splitDocSentences(text string) []string {
	var out []string
	cur := strings.TrimSpace(text)
	for cur != "" {
		idx := -1
		for i := 0; i < len(cur); i++ {
			if cur[i] == '.' || cur[i] == ';' {
				if i+1 >= len(cur) || cur[i+1] == ' ' {
					// Skip decimal numbers like 1.5x or filenames like config.toml
					if cur[i] == '.' && i > 0 && cur[i-1] >= '0' && cur[i-1] <= '9' && i+1 < len(cur) && cur[i+1] >= '0' && cur[i+1] <= '9' {
						continue
					}
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			out = append(out, strings.TrimSpace(cur))
			break
		}
		part := strings.TrimSpace(cur[:idx+1])
		if part != "" {
			out = append(out, part)
		}
		cur = strings.TrimSpace(cur[idx+1:])
	}
	return out
}

// AnswerCielQuestion produces a grounded, extractive multi-turn RAG answer over
// Ciel's docs and live session state — 100% local, zero LLM/API calls.
func AnswerCielQuestion(question string, snap SessionSnapshot) ChatTurn {
	t0 := time.Now()
	q := strings.TrimSpace(question)
	isPT := looksPortuguese(q)

	if ans, ok := answerSessionQuery(q, isPT, snap); ok {
		return ChatTurn{
			Question:  q,
			Answer:    ans,
			Sources:   []DocEntry{{Category: "STATE", Title: "Active Session State", Summary: ans}},
			ElapsedMS: int(time.Since(t0).Milliseconds()),
			IsPT:      isPT,
		}
	}

	tokens := tokenizeQuery(q)
	if len(tokens) == 0 {
		msg := "Try asking about a feature, shortcut, or your session (e.g. EQ, Studio, lyrics, daemon, theme, Windows/macOS)."
		if isPT {
			msg = "Pergunte sobre um recurso, atalho ou sua sessão (ex.: EQ, Studio, letras, daemon, tema, Windows/macOS)."
		}
		return ChatTurn{Question: q, Answer: msg, ElapsedMS: int(time.Since(t0).Milliseconds()), IsPT: isPT}
	}

	// Compute IDF across doc entries for BM25-style weighting.
	nDocs := float64(len(cielDocs))
	df := make(map[string]float64, len(tokens))
	for _, tok := range tokens {
		for _, d := range cielDocs {
			hay := strings.ToLower(d.Title + " " + d.Keywords + " " + d.Summary)
			if strings.Contains(hay, tok) {
				df[tok]++
			}
		}
	}
	idf := func(tok string) float64 {
		return math.Log(1.0 + (nDocs-df[tok]+0.5)/(df[tok]+0.5))
	}

	type scoredDoc struct {
		entry DocEntry
		score float64
		idx   int
	}
	var docHits []scoredDoc
	for i, d := range cielDocs {
		titleL := strings.ToLower(d.Title)
		kwL := strings.ToLower(d.Keywords)
		sumL := strings.ToLower(d.Summary)
		score := 0.0
		for _, tok := range tokens {
			w := idf(tok)
			if strings.Contains(titleL, tok) {
				score += w * 3.0
			}
			if strings.Contains(kwL, tok) {
				score += w * 2.0
			}
			if strings.Contains(sumL, tok) {
				score += w * 1.0
			}
		}
		if score > 0 {
			docHits = append(docHits, scoredDoc{entry: d, score: score, idx: i})
		}
	}
	sort.Slice(docHits, func(i, j int) bool {
		if docHits[i].score != docHits[j].score {
			return docHits[i].score > docHits[j].score
		}
		return docHits[i].idx < docHits[j].idx
	})

	if len(docHits) == 0 {
		msg := "I couldn't find a matching section in Ciel's docs. Try asking about: EQ, visualizers, Studio, lyrics, themes, daemon, config.toml, shortcuts, or AI Copilot."
		if isPT {
			msg = "Não encontrei isso na documentação do Ciel. Tente perguntar sobre: EQ, visualizers, Studio, letras, temas, daemon, config.toml, atalhos ou AI Copilot."
		}
		return ChatTurn{Question: q, Answer: msg, ElapsedMS: int(time.Since(t0).Milliseconds()), IsPT: isPT}
	}

	// Pick top 1-2 source docs and extract the highest-scoring sentences cleanly.
	maxDocs := min(2, len(docHits))
	sources := make([]DocEntry, maxDocs)
	for i := 0; i < maxDocs; i++ {
		sources[i] = docHits[i].entry
	}

	type sentHit struct {
		text  string
		score float64
		order int
	}
	var sents []sentHit
	order := 0
	for di, sd := range docHits[:maxDocs] {
		docBoost := 1.0
		if di == 0 {
			docBoost = 1.4
		}
		for _, s := range splitDocSentences(sd.entry.Summary) {
			sl := strings.ToLower(s)
			sc := 0.0
			for _, tok := range tokens {
				if strings.Contains(sl, tok) {
					sc += idf(tok)
				}
			}
			sents = append(sents, sentHit{text: s, score: sc * docBoost, order: order})
			order++
		}
	}
	sort.Slice(sents, func(i, j int) bool {
		if sents[i].score != sents[j].score {
			return sents[i].score > sents[j].score
		}
		return sents[i].order < sents[j].order
	})

	take := min(3, len(sents))
	chosen := append([]sentHit(nil), sents[:take]...)
	sort.Slice(chosen, func(i, j int) bool { return chosen[i].order < chosen[j].order })

	var ansParts []string
	for _, c := range chosen {
		if c.score > 0 || len(ansParts) == 0 {
			ansParts = append(ansParts, c.text)
		}
	}
	answer := strings.Join(ansParts, " ")

	return ChatTurn{
		Question:  q,
		Answer:    answer,
		Sources:   sources,
		ElapsedMS: int(time.Since(t0).Milliseconds()),
		IsPT:      isPT,
	}
}
