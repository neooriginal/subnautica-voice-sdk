// Command pdavoice speaks English or German: it writes a WAV file or serves POST /speak.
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
	"github.com/neooriginal/subnautica-voice-sdk/de"
)

const limit = 500

// languages maps a language code to its model; nil is the built-in English one.
var languages = map[string]*pdavoice.Model{"en": nil, "de": &de.Model}

func load(lang string) *pdavoice.Voice {
	v, err := pdavoice.New(pdavoice.Options{Model: languages[lang]})
	if err != nil {
		log.Fatal(err)
	}
	return v
}

func main() {
	lang := flag.String("lang", "en", "en or de")
	out := flag.String("o", "out.wav", "output file")
	serve := flag.String("serve", "", "serve POST /speak on this address, e.g. 127.0.0.1:8000")
	flag.Parse()
	if _, ok := languages[*lang]; !ok {
		log.Fatalf("unknown language %q: use en or de", *lang)
	}

	if *serve == "" {
		a, err := load(*lang).Synthesize(strings.Join(flag.Args(), " "))
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(*out, a.WAV(), 0o644); err != nil {
			log.Fatal(err)
		}
		return
	}

	voices := map[string]*pdavoice.Voice{}
	for code := range languages {
		voices[code] = load(code)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /speak", func(w http.ResponseWriter, r *http.Request) {
		req := struct {
			Text string `json:"text"`
			Lang string `json:"lang"`
		}{Lang: *lang} // -lang is the default for requests without one
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10_000)).Decode(&req)
		v := voices[req.Lang]
		if err != nil || v == nil || strings.TrimSpace(req.Text) == "" || len([]rune(req.Text)) > limit {
			http.Error(w, `send {"text": "...", "lang": "en"|"de"} with 1-500 characters`, http.StatusBadRequest)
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
