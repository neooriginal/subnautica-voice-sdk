package pdavoice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWAVHeader(t *testing.T) {
	a := Audio{Samples: []float32{0, 2, -2}, SampleRate: 22050}
	b := a.WAV()
	if len(b) != 50 || string(b[:4]) != "RIFF" || string(b[36:40]) != "data" {
		t.Fatalf("bad wav: %d bytes", len(b))
	}
}

func TestDownloadRejectsWrongFile(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("nope")) }))
	defer s.Close()
	old := modelURL
	modelURL = s.URL
	defer func() { modelURL = old }()
	if _, err := prepare(Options{CacheDir: t.TempDir()}); err == nil {
		t.Fatal("accepted a file with the wrong checksum")
	}
}

// Needs the real model: PDA_MODEL=/path/to/pda.onnx go test
func testVoice(tb testing.TB, threads int) *Voice {
	path := os.Getenv("PDA_MODEL")
	if path == "" {
		tb.Skip("set PDA_MODEL to run")
	}
	// One shared directory: the engine keeps the first phoneme data path it sees.
	dir := filepath.Join(os.TempDir(), "subnautica-voice-test")
	v, err := New(Options{ModelPath: path, CacheDir: dir, Threads: threads})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(v.Close)
	return v
}

const sample = "Welcome aboard, captain. All systems are online. Oxygen levels are critical."

func TestSynthesizeAndStream(t *testing.T) {
	v := testVoice(t, 0)
	a, err := v.Synthesize(sample)
	if err != nil || a.SampleRate != 22050 || a.Duration().Seconds() < 3 {
		t.Fatalf("got %v at %d Hz, err %v", a.Duration(), a.SampleRate, err)
	}
	chunks := 0
	stop := errors.New("stop")
	err = v.Stream(context.Background(), sample, func([]float32, int) error { chunks++; return stop })
	if !errors.Is(err, stop) || chunks != 1 {
		t.Fatalf("stream did not stop after first chunk: %d, %v", chunks, err)
	}
	v.Close()
	if _, err := v.Synthesize("hi"); !errors.Is(err, ErrClosed) {
		t.Fatalf("want ErrClosed, got %v", err)
	}
}

func BenchmarkSynthesize(b *testing.B) {
	for _, n := range []int{1, 2, 4, 6, 8} {
		b.Run(string(rune('0'+n))+"threads", func(b *testing.B) {
			v := testVoice(b, n)
			var seconds float64
			for b.Loop() {
				a, err := v.Synthesize(sample)
				if err != nil {
					b.Fatal(err)
				}
				seconds += a.Duration().Seconds()
			}
			b.ReportMetric(seconds/b.Elapsed().Seconds(), "x-realtime")
		})
	}
}

func TestSplitPieces(t *testing.T) {
	got := splitPieces("Warnung. Sauerstoff bei 3,5 Prozent, sofort auftauchen! Ende")
	want := []string{"Warnung.", "Sauerstoff bei 3,5 Prozent,", "sofort auftauchen!", "Ende"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}
