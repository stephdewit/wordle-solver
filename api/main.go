package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/stephdewit/wordle-solver/solver"
)

const length = 5

var cachedWords []solver.Word

var version = "dev"

func main() {
	enableCORS := flag.Bool("cors", false, "enable CORS middleware")
	flag.Parse()

	log.Printf("wordle-solver-api %s", version)

	var err error
	cachedWords, err = solver.LoadWords(length, false)
	if err != nil {
		log.Fatalf("failed to load word list: %v", err)
	}
	log.Printf("loaded %d words", len(cachedWords))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	suggestHandler, infoHandler := handleSuggest, handleInfo
	if *enableCORS {
		suggestHandler, infoHandler = cors(handleSuggest), cors(handleInfo)
		log.Println("CORS enabled")
	}
	http.HandleFunc("/suggestions", suggestHandler)
	http.HandleFunc("/suggestions/info", infoHandler)

	addr := ":" + port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
