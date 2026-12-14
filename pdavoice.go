// Package pdavoice speaks text in the voice of the Subnautica PDA, offline.
//
//	v, err := pdavoice.New(pdavoice.Options{})
//	audio, err := v.Synthesize("Welcome aboard, captain.")
//	os.WriteFile("out.wav", audio.WAV(), 0o644)
//
// The first New downloads the voice model (63 MB) into the user cache directory.
// Requires cgo.
package pdavoice

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"slices"
	"strings"
	"sync"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/sherpa_onnx"
)

// Options configures a Voice. The zero value is ready to use.
type Options struct {
	// Model selects the voice. Default: English. For German use the de package:
	// Options{Model: &de.Model}.
	Model *Model
	// CacheDir holds the model and phoneme data. Default: <user cache>/subnautica-voice.
	// The engine keeps the first phoneme data path for the whole process, so use
	// one directory per process and do not delete it while running.
	CacheDir string
	// ModelPath is a local copy of pda.onnx. If empty the model is downloaded once.
	ModelPath string
	// Threads used per synthesis. Default: up to 4.
	Threads int
	// Speed of speech; 1 (default) is normal, 1.2 is faster.
	Speed float32
}

// Model is an additional voice, such as the one in the de package.
type Model struct {
	Name     string // file name prefix in the cache, e.g. "pda-de"
	ONNX     []byte // Piper VITS model, 22050 Hz, single speaker
	Tokens   []byte // "<phoneme> <id>" per line
	Voice    string // espeak-ng voice, e.g. "de"
	Language string // e.g. "German"
	// EspeakData holds extra files under espeak-ng-data/ that Voice needs.
	EspeakData fs.FS
}

// Voice is a loaded model. It is safe for concurrent use; calls are serialized.
type Voice struct {
	mu    sync.Mutex
	tts   *sherpa.OfflineTts
	speed float32
}

// ErrClosed is returned after Close.
var ErrClosed = errors.New("pdavoice: voice is closed")

// New loads the voice. Keep the Voice and reuse it: loading costs far more than speaking.
func New(o Options) (*Voice, error) {
	files, err := prepare(o)
	if err != nil {
		return nil, fmt.Errorf("pdavoice: %w", err)
	}
	if o.Threads <= 0 {
		o.Threads = min(4, runtime.NumCPU())
	}
	if o.Speed <= 0 {
		o.Speed = 1
	}
	var c sherpa.OfflineTtsConfig
	c.Model.Vits.Model = files.model
	c.Model.Vits.Tokens = files.tokens
	c.Model.Vits.DataDir = files.espeak
	c.Model.Vits.NoiseScale = 0.667
	c.Model.Vits.NoiseScaleW = 0.8
	c.Model.Vits.LengthScale = 1
	c.Model.NumThreads = o.Threads
	c.Model.Provider = "cpu"
	c.MaxNumSentences = 1 // one chunk per sentence, so Stream starts early

	tts := sherpa.NewOfflineTts(&c)
	if tts == nil {
		return nil, errors.New("pdavoice: the speech engine could not load the model")
	}
	return &Voice{tts: tts, speed: o.Speed}, nil
}

// Stream synthesizes text sentence by sentence, calling fn with each chunk of
// mono samples in [-1, 1] as soon as it is ready. An error from fn, or a
// cancelled ctx, stops synthesis after the current sentence. fn must not call
// back into the same Voice.
func (v *Voice) Stream(ctx context.Context, text string, fn func(samples []float32, sampleRate int) error) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("pdavoice: text is empty")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.tts == nil {
		return ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rate := v.tts.SampleRate()
	var stop error
	chunks := 0
	v.tts.GenerateWithProgressCallback(text, 0, v.speed, func(s []float32, _ float32) bool {
		chunks++
		if stop = ctx.Err(); stop == nil {
			// The engine owns s only for the duration of this call.
			stop = fn(slices.Clone(s), rate)
		}
		return stop == nil
	})
	if stop == nil && chunks == 0 {
		return errors.New("pdavoice: no audio was produced")
	}
	return stop
}

// Synthesize returns the whole text as one piece of audio.
func (v *Voice) Synthesize(text string) (Audio, error) {
	var a Audio
	err := v.Stream(context.Background(), text, func(s []float32, rate int) error {
		a.Samples, a.SampleRate = append(a.Samples, s...), rate
		return nil
	})
	return a, err
}

// Close frees the model. It is safe to call twice.
func (v *Voice) Close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.tts != nil {
		sherpa.DeleteOfflineTts(v.tts)
		v.tts = nil
	}
}
