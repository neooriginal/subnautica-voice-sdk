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
	"time"
	"unicode"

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
	// Plain turns off a model's pauses, tone filter and effects (German has them).
	Plain bool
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

	// Optional shaping, skipped with Options.Plain. With a pause set, text is
	// spoken piece by piece, split after sentences and commas.
	LengthScale   float32       // phoneme length; 0 means 1
	SentencePause time.Duration // silence after . ! ?
	CommaPause    time.Duration // silence after , ; :
	ToneFilter    []float32     // linear-phase FIR filter at the model's sample rate
	EffectMix     float32       // share of the PDA effect chain, 0 to 1
}

func (m *Model) shaped() bool {
	return m != nil && (m.SentencePause > 0 || m.CommaPause > 0 || len(m.ToneFilter) > 0 || m.EffectMix > 0)
}

// Voice is a loaded model. It is safe for concurrent use; calls are serialized.
type Voice struct {
	mu    sync.Mutex
	tts   *sherpa.OfflineTts
	speed float32
	shape *Model // nil: speak as the engine does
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
	if m := o.Model; m != nil && m.LengthScale > 0 && !o.Plain {
		c.Model.Vits.LengthScale = m.LengthScale
	}
	c.Model.NumThreads = o.Threads
	c.Model.Provider = "cpu"
	c.MaxNumSentences = 1 // one chunk per sentence, so Stream starts early

	tts := sherpa.NewOfflineTts(&c)
	if tts == nil {
		return nil, errors.New("pdavoice: the speech engine could not load the model")
	}
	v := &Voice{tts: tts, speed: o.Speed}
	if o.Model.shaped() && !o.Plain {
		v.shape = o.Model
	}
	return v, nil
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
	if v.shape != nil {
		return v.streamShaped(ctx, text, rate, fn)
	}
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

// streamShaped speaks each piece of text on its own, shapes it, and adds the pause.
func (v *Voice) streamShaped(ctx context.Context, text string, rate int, fn func([]float32, int) error) error {
	m := v.shape
	pieces := splitPieces(text)
	spoken := 0
	for i, p := range pieces {
		if err := ctx.Err(); err != nil {
			return err
		}
		a := v.tts.Generate(p, 0, v.speed)
		if a == nil || len(a.Samples) == 0 {
			continue
		}
		s := postProcess(a.Samples, rate, m)
		if i < len(pieces)-1 {
			pause := m.SentencePause
			if strings.ContainsAny(p[len(p)-1:], ",;:") {
				pause = m.CommaPause
			}
			if m.EffectMix > 0 { // the chain already adds a lead-in and a short tail
				pause -= time.Duration((1.0/20 + tailKeep) * float64(time.Second))
			}
			s = append(s, make([]float32, max(0, int(pause.Seconds()*float64(rate))))...)
		}
		spoken++
		if err := fn(s, rate); err != nil {
			return err
		}
	}
	if spoken == 0 {
		return errors.New("pdavoice: no audio was produced")
	}
	return nil
}

// splitPieces splits after . ! ? , ; : that end a word, keeping the mark.
func splitPieces(text string) []string {
	var out []string
	start := 0
	r := []rune(text)
	for i, c := range r {
		end := i == len(r)-1 || unicode.IsSpace(r[i+1])
		if strings.ContainsRune(".!?,;:", c) && end {
			if p := strings.TrimSpace(string(r[start : i+1])); strings.ContainsFunc(p, unicode.IsLetter) || strings.ContainsFunc(p, unicode.IsDigit) {
				out = append(out, p)
			}
			start = i + 1
		}
	}
	if p := strings.TrimSpace(string(r[start:])); p != "" {
		out = append(out, p)
	}
	return out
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
