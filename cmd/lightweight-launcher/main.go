package main

import (
	"log"
	"os"

	"github.com/TCNOco/stream-deck-lightweight-launcher/internal/plugin"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	args, err := plugin.ParseArgs(os.Args[1:])
	if err != nil {
		log.Printf("invalid Stream Deck arguments: %v", err)
		os.Exit(2)
	}

	if err := plugin.Run(args); err != nil {
		log.Printf("plugin stopped: %v", err)
		os.Exit(1)
	}
}
