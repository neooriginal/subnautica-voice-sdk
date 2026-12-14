package de

import (
	"os"
	"path/filepath"
	"testing"

	pdavoice "github.com/neooriginal/subnautica-voice-sdk"
)

const sample = "Warnung. Der Sauerstoff reicht noch für dreißig Sekunden."

func TestGerman(t *testing.T) {
	dir := filepath.Join(os.TempDir(), "subnautica-voice-test-de")
	v, err := pdavoice.New(pdavoice.Options{Model: &Model, CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	a, err := v.Synthesize(sample)
	if err != nil || a.Duration().Seconds() < 2 {
		t.Fatalf("got %v, err %v", a.Duration(), err)
	}
	p, err := pdavoice.New(pdavoice.Options{Model: &Model, CacheDir: dir, Plain: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	b, err := p.Synthesize(sample)
	if err != nil || b.Duration() >= a.Duration() {
		t.Fatalf("plain %v should be shorter than shaped %v (err %v)", b.Duration(), a.Duration(), err)
	}
	if out := os.Getenv("WAV_OUT"); out != "" {
		os.WriteFile(out, a.WAV(), 0o644)
	}
}
