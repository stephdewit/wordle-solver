package main

import (
	"encoding/json"
	"net/http"

	"github.com/stephdewit/wordle-solver/solver"
)

type server struct {
	words []solver.Word
}

func newHandler(words []solver.Word, enableCORS bool) http.Handler {
	s := &server{words: words}

	suggest, info := s.handleSuggest, s.handleInfo
	if enableCORS {
		suggest, info = cors(suggest), cors(info)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/suggestions", suggest)
	mux.HandleFunc("/suggestions/info", info)
	return mux
}

func (s *server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	var req SuggestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if err := req.validate(length); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	candidates := s.words
	guessedWords := make([]string, len(req.Guesses))
	for i, g := range req.Guesses {
		candidates = solver.FilterWords(candidates, g.Word, g.Result)
		guessedWords[i] = g.Word
	}

	const max = 10
	suggestions := make([]string, 0, min(max, len(candidates)))
	for i, word := range candidates {
		if i >= max {
			break
		}
		suggestions = append(suggestions, word.Value)
	}

	probeWords := solver.BestProbes(candidates, s.words, guessedWords)
	probes := make([]string, len(probeWords))
	for i, word := range probeWords {
		probes[i] = word.Value
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(SuggestResponse{
		Suggestions: suggestions,
		Probes:      probes,
		Total:       len(candidates),
	})
}

func (s *server) handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(InfoResponse{
		Version: version,
		Length:  length,
		Words:   len(s.words),
	})
}
