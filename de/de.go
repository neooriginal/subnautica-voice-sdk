// Package de is the German PDA voice. Importing it embeds the model (63 MB).
//
//	v, err := pdavoice.New(pdavoice.Options{Model: &de.Model})
package de

import (
	"embed"
	"encoding/binary"
	"math"
	"time"

	pdavoice "github.com/neooriginal/subnautica-voice-sdk"
)

//go:embed de_pda.onnx
var onnx []byte

//go:embed tokens.txt
var tokens []byte

// Tone filter matching the English PDA's frequency balance (little-endian float32).
//
//go:embed eq.f32
var eq []byte

// German dictionary from espeak-ng (GPL-3.0, see espeak-ng-data/COPYING).
//
//go:embed espeak-ng-data
var espeakData embed.FS

// Model is the German voice, for pdavoice.Options.
// Pauses, tone filter and a light effect mix make it closer to the in-game PDA;
// pdavoice.Options{Plain: true} turns them off.
var Model = pdavoice.Model{
	Name: "pda-de", ONNX: onnx, Tokens: tokens, Voice: "de", Language: "German", EspeakData: espeakData,
	LengthScale: 1.08, SentencePause: 600 * time.Millisecond, CommaPause: 300 * time.Millisecond,
	ToneFilter: floats(eq), EffectMix: 0.18,
}

func floats(b []byte) []float32 {
	f := make([]float32, len(b)/4)
	for i := range f {
		f[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return f
}
