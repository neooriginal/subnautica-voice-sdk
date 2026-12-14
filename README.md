# subnautica-voice-sdk

The Subnautica PDA voice for Go, in English and German. Offline.

| Language | `Options` | Install |
| --- | --- | --- |
| English | `pdavoice.Options{}` | `go get github.com/neooriginal/subnautica-voice-sdk` |
| German | `pdavoice.Options{Model: &de.Model}` | also `go get github.com/neooriginal/subnautica-voice-sdk/de` |

## Use in Go

```go
import (
	pdavoice "github.com/neooriginal/subnautica-voice-sdk"
	"github.com/neooriginal/subnautica-voice-sdk/de"
)

english, err := pdavoice.New(pdavoice.Options{}) // load once, reuse
german, err := pdavoice.New(pdavoice.Options{Model: &de.Model})

audio, err := german.Synthesize("Willkommen an Bord.")
os.WriteFile("out.wav", audio.WAV(), 0o644)
```

Each voice speaks one language, so pick the voice by the language of your text.
German adds pauses, a tone filter and a light PDA effect by default; `Options{Model: &de.Model, Plain: true}` gives the raw voice.
`Stream` delivers long text sentence by sentence:

```go
err = english.Stream(ctx, text, func(samples []float32, rate int) error { return play(samples, rate) })
```

## Command line and HTTP

From a clone of this repo:

```sh
cd de
go run ./cmd/pdavoice -o out.wav "Oxygen levels are critical."
go run ./cmd/pdavoice -lang de -o out.wav "Der Sauerstoff wird knapp."
go run ./cmd/pdavoice -serve 127.0.0.1:8000
curl -d '{"text":"Hallo.","lang":"de"}' localhost:8000/speak -o out.wav
```

The server has no authentication.

## Notes

- Needs cgo (Windows: MinGW-w64). The English model (63 MB) downloads on first use; the German one is embedded.
- About 40x faster than real time on an Apple M4.
- To ship a binary, put the [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) shared libraries with it.
  On Windows the DLLs must sit next to the `.exe` (`PATH` is not enough: Windows has its own older
  `onnxruntime.dll`). Get them from `lib/` in `go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-windows`.

## Credits and legal

Unofficial fan project, not affiliated with Unknown Worlds Entertainment.

- English model: [Aquaaa123/piper-tts-pda-subnautica](https://huggingface.co/Aquaaa123/piper-tts-pda-subnautica).
  The German model is derived from it, fine-tuned on the CC0 [kerstin](https://github.com/rhasspy/dataset-voice-kerstin) voice.
- German model on Hugging Face: [neooriginal/subnautica-pda-voice-de](https://huggingface.co/neooriginal/subnautica-pda-voice-de).
  No licence is granted for the voice: personal, non-commercial use only.
- German effect chain: ported from [32Kallies/SnPdaVoice](https://github.com/32Kallies/SnPdaVoice) (MIT).
- `espeak-ng-data/`: [espeak-ng](https://github.com/espeak-ng/espeak-ng), GPL-3.0. Distributed binaries are GPL-3.0.
