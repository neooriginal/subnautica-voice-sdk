# subnautica-voice-sdk

Speak text in the voice of the Subnautica PDA from Go. Offline, no API keys, no Python.

```sh
go env -w GOPRIVATE=github.com/neooriginal/*   # private repo
go get github.com/neooriginal/subnautica-voice-sdk
```

```go
v, err := pdavoice.New(pdavoice.Options{}) // keep it and reuse it
if err != nil {
	log.Fatal(err)
}
defer v.Close()

audio, err := v.Synthesize("Welcome aboard, captain.")
os.WriteFile("out.wav", audio.WAV(), 0o644)

// Lowest latency: play each sentence as soon as it is ready.
v.Stream(ctx, longText, func(samples []float32, rate int) error { return play(samples, rate) })
```

Command line and HTTP server:

```sh
go run ./cmd/pdavoice -o out.wav "Oxygen levels are critical."
go run ./cmd/pdavoice -serve 127.0.0.1:8000   # POST /speak {"text":"..."}
```

The server has no authentication; keep it on localhost or put it behind something that has.

## German

German is a separate module, so English-only programs don't download it.

```sh
go get github.com/neooriginal/subnautica-voice-sdk/de
```

```go
import "github.com/neooriginal/subnautica-voice-sdk/de"

v, err := pdavoice.New(pdavoice.Options{Model: &de.Model})
```

The model (63 MB) is embedded in your binary and runs as fast as the English one. Both can be
loaded in one program if they use the same `CacheDir`. It was fine-tuned from the CC0
[kerstin](https://github.com/rhasspy/dataset-voice-kerstin) German voice, using recordings converted
to the PDA voice. Some long words come out slightly wrong ("identifiziert").

## Requirements

- Go with cgo enabled and a C compiler (Windows: MinGW-w64).
- macOS (arm64, amd64), Linux or Windows, on the architectures
  [sherpa-onnx-go](https://github.com/k2-fsa/sherpa-onnx-go) ships libraries for.
- The first `New` downloads the model (63 MB, checksum verified) into the user cache directory.
  Set `Options.ModelPath` to use a local copy instead.

**Windows:** the DLLs must be on `PATH` or next to the `.exe`, also for `go run` and `go test`.
They are in `lib/x86_64-pc-windows-gnu` of `go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-windows`.

## Speed

Apple M4, 4 threads (the default): 36 to 44 times faster than real time, about 0.5 s to load,
first sentence of a longer text in under 0.1 s, about 370 MB peak memory.
int8 quantization was 5x slower and CoreML crashed, so the model runs unmodified on the CPU.

## Shipping a binary

The engine is a set of shared libraries, linked from your Go module cache. A binary copied to
another machine needs them alongside it (about 32 MB). On macOS arm64:

```sh
go build -ldflags '-extldflags "-Wl,-rpath,@executable_path"' ./cmd/pdavoice
cp "$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-macos)"/lib/aarch64-apple-darwin/*.dylib .
```

On Linux use `-extldflags "-Wl,-rpath,\$ORIGIN"` and copy the `.so` files; on Windows copy the `.dll` files.
Only the macOS command has been tried.

## Third-party material

- Voice model: [Aquaaa123/piper-tts-pda-subnautica](https://huggingface.co/Aquaaa123/piper-tts-pda-subnautica).
  It states no licence and is presumably trained on game audio. Personal use only; do not
  redistribute it. It is downloaded at run time and is not stored in this repo.
- The German model in `de/` is derived from that voice, so the same restriction applies. Keep the repo private.
- `espeak-ng-data/`: from [espeak-ng](https://github.com/espeak-ng/espeak-ng), GPL-3.0. The engine
  also links espeak-ng, so treat distributed binaries as GPL-3.0.
- Engine: [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx), Apache-2.0.

Subnautica belongs to Unknown Worlds Entertainment. This project is not affiliated with them.
