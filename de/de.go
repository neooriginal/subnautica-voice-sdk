// Package de is the German PDA voice. Importing it embeds the model (63 MB).
//
//	v, err := pdavoice.New(pdavoice.Options{Model: &de.Model})
package de

import (
	"embed"

	pdavoice "github.com/neooriginal/subnautica-voice-sdk"
)

//go:embed de_pda.onnx
var onnx []byte

//go:embed tokens.txt
var tokens []byte

// German dictionary from espeak-ng (GPL-3.0, see espeak-ng-data/COPYING).
//
//go:embed espeak-ng-data
var espeakData embed.FS

// Model is the German voice, for pdavoice.Options.
var Model = pdavoice.Model{
	Name: "pda-de", ONNX: onnx, Tokens: tokens, Voice: "de", Language: "German", EspeakData: espeakData,
}
