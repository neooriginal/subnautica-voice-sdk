// Command pdavoice writes a WAV file, or serves POST /speak.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	pdavoice "github.com/neooriginal/subnautica-voice-sdk"
)

const limit = 500

func main() {
	out := flag.String("o", "out.wav", "output file")
	serve := flag.String("serve", "", "serve POST /speak on this address, e.g. 127.0.0.1:8000")
	model := flag.String("model", "", "local pda.onnx (default: download once)")
	flag.Parse()

	v, err := pdavoice.New(pdavoice.Options{ModelPath: *model})
	if err != nil {
		log.Fatal(err)
	}
	defer v.Close()

	if *serve == "" {
		a, err := v.Synthesize(strings.Join(flag.Args(), " "))
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(*out, a.WAV(), 0o644); err != nil {
			log.Fatal(err)
		}
		return
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /speak", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Text string `json:"text"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10_000)).Decode(&req)
		if err != nil || strings.TrimSpace(req.Text) == "" || len([]rune(req.Text)) > limit {
			http.Error(w, "send {\"text\": \"...\"} with 1-500 characters", http.StatusBadRequest)
			return
		}
		a, err := v.Synthesize(req.Text)
		if err != nil {
			log.Print(err)
			http.Error(w, "generation failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(a.WAV())
	})
	log.Printf("listening on http://%s/speak", *serve)
	s := &http.Server{Addr: *serve, Handler: mux, ReadTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}
