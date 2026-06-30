package main

import (
	"flag"
	"log"

	"github.com/vedadiyan/zenith/server"
)

func main() {
	addr := flag.String("addr", ":6379", "listen address")
	flag.Parse()

	srv := server.New(*addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
