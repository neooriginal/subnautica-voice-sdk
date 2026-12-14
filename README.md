# subnautica-voice-sdk

The Subnautica PDA voice for Go, in English and German. Offline.

```sh
go get github.com/neooriginal/subnautica-voice-sdk
go get github.com/neooriginal/subnautica-voice-sdk/de   # German, optional
```

```go
v, err := pdavoice.New(pdavoice.Options{}) // German: Options{Model: &de.Model}
if err != nil {
	log.Fatal(err)
}
defer v.Close()

audio, err := v.Synthesize("Welcome aboard, captain.")
os.WriteFile("out.wav", audio.WAV(), 0o644)
```

`v.Stream` returns audio sentence by sentence.

```sh
go run ./cmd/pdavoice -o out.wav "Oxygen levels are critical."   # English
go run ./cmd/pdavoice -serve 127.0.0.1:8000                      # POST /speak {"text":"..."}, no auth
```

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
  No licence is granted for the voice: personal, non-commercial use only.
- `espeak-ng-data/`: [espeak-ng](https://github.com/espeak-ng/espeak-ng), GPL-3.0. Distributed binaries are GPL-3.0.
