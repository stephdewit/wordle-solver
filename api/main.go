package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/stephdewit/wordle-solver/solver"
)

const length = 5

var version = "dev"

func main() {
	enableCORS := flag.Bool("cors", false, "enable CORS middleware")
	flag.Parse()

	log.Printf("wordle-solver-api %s", version)

	words, err := solver.LoadWords(length, false)
	if err != nil {
		log.Fatalf("failed to load word list: %v", err)
	}
	log.Printf("loaded %d words", len(words))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if *enableCORS {
		log.Println("CORS enabled")
	}
	handler := newHandler(words, *enableCORS)

	addr := ":" + port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
