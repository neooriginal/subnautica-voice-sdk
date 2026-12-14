package pdavoice

import (
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const modelSHA256 = "3673408c1124e69f3a6eb1276f8504186164319b22508990e4a1eb7f552c5921"

// Pinned to one revision so the download cannot change underneath users.
var modelURL = "https://huggingface.co/Aquaaa123/piper-tts-pda-subnautica/resolve/e163d4a8022202b1e8692a73bfde2c3d94d8b291/pda.onnx"

//go:embed tokens.txt
var tokens []byte

// English-only subset of espeak-ng-data (GPL-3.0, see espeak-ng-data/COPYING).
//
//go:embed espeak-ng-data
var espeakData embed.FS

type files struct{ model, tokens, espeak string }

// prepare makes sure everything the engine needs exists on disk.
func prepare(o Options) (files, error) {
	dir := o.CacheDir
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return files{}, err
		}
		dir = filepath.Join(base, "subnautica-voice")
	}
	f := files{espeak: filepath.Join(dir, "espeak-ng-data")}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return f, err
	}
	if err := copyTree(espeakData, dir); err != nil {
		return f, err
	}

	if m := o.Model; m != nil {
		sum := sha256.Sum256(m.ONNX)
		f.model = filepath.Join(dir, m.Name+"-"+hex.EncodeToString(sum[:6])+".onnx")
		f.tokens = filepath.Join(dir, m.Name+"-tokens.txt")
		if m.EspeakData != nil {
			if err := copyTree(m.EspeakData, dir); err != nil {
				return f, err
			}
		}
		if err := writeFile(f.tokens, m.Tokens); err != nil {
			return f, err
		}
		meta := metadata(m.Language, m.Voice)
		return f, writeFile(f.model, slices.Concat(m.ONNX, meta))
	}

	f.model = filepath.Join(dir, "pda-"+modelSHA256[:12]+".onnx")
	f.tokens = filepath.Join(dir, "tokens.txt")
	if err := writeFile(f.tokens, tokens); err != nil {
		return f, err
	}
	if _, err := os.Stat(f.model); err == nil {
		return f, nil
	}
	raw, err := readModel(o.ModelPath)
	if err != nil {
		return f, err
	}
	return f, writeFile(f.model, append(raw, metadata("English", "en-us")...))
}

// copyTree writes every file of src below dir.
func copyTree(src fs.FS, dir string) error {
	return fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		return writeFile(dst, b)
	})
}

// writeFile writes atomically and skips files that already have the right size.
func writeFile(path string, data []byte) error {
	if st, err := os.Stat(path); err == nil && st.Size() == int64(len(data)) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func readModel(path string) ([]byte, error) {
	var r io.ReadCloser
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		r = file
	} else {
		client := http.Client{Timeout: 10 * time.Minute}
		res, err := client.Get(modelURL)
		if err != nil {
			return nil, fmt.Errorf("download model: %w", err)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return nil, fmt.Errorf("download model: %s", res.Status)
		}
		r = res.Body
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, 100<<20))
	if err != nil {
		return nil, fmt.Errorf("read model: %w", err)
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != modelSHA256 {
		return nil, fmt.Errorf("model checksum mismatch: not the expected pda.onnx")
	}
	return b, nil
}

// metadata returns the ONNX metadata_props (ModelProto field 14) the engine
// needs to treat a Piper model as VITS. Appending protobuf fields to a message
// merges them, so the model does not have to be parsed.
func metadata(language, voice string) []byte {
	kv := map[string]string{
		"model_type": "vits", "comment": "piper", "language": language, "voice": voice,
		"has_espeak": "1", "n_speakers": "1", "sample_rate": "22050",
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, strings.Compare)

	str := func(b []byte, tag byte, s string) []byte {
		return append(binary.AppendUvarint(append(b, tag), uint64(len(s))), s...)
	}
	var out []byte
	for _, k := range keys {
		entry := str(str(nil, 1<<3|2, k), 2<<3|2, kv[k])
		out = str(out, 14<<3|2, string(entry))
	}
	return out
}
