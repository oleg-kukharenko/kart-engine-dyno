// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"log"
	"net/http"
	"os"
)

func telemetryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "cannot read body", http.StatusBadRequest)
		return
	}
	log.Printf("vps telemetry: %s", string(body))
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	http.HandleFunc("/telemetry", telemetryHandler)
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	addr := os.Getenv("VPS_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("vps_receiver: listening %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("vps_receiver: %v", err)
	}
}
