package main

import (
	"log/slog"
	"net/http"
	"os"

	"toyoko/internal/api"
	"toyoko/internal/node"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	docker, err := node.NewDocker()
	if err != nil {
		log.Error("start", slog.Any("err", err))
		os.Exit(1)
	}
	defer docker.Close()

	log.Info("listening", slog.String("addr", ":8080"))
	if err := http.ListenAndServe(":8080", api.New(docker, log).Handler()); err != nil {
		log.Error("serve", slog.Any("err", err))
	}
}
