package pdavoice

import (
	"encoding/binary"
	"time"
)

// Audio is mono sound with samples in [-1, 1].
type Audio struct {
	Samples    []float32
	SampleRate int
}

// Duration of the audio.
func (a Audio) Duration() time.Duration {
	if a.SampleRate == 0 {
		return 0
	}
	return time.Duration(len(a.Samples)) * time.Second / time.Duration(a.SampleRate)
}

// PCM16 returns the samples as 16-bit little-endian PCM.
func (a Audio) PCM16() []byte { return appendPCM(make([]byte, 0, 2*len(a.Samples)), a.Samples) }

// WAV returns the audio as a complete 16-bit mono WAV file.
func (a Audio) WAV() []byte {
	n := uint32(2 * len(a.Samples))
	le := binary.LittleEndian
	b := make([]byte, 0, 44+n)
	b = append(b, "RIFF"...)
	b = le.AppendUint32(b, 36+n)
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1) // PCM
	b = le.AppendUint16(b, 1) // mono
	b = le.AppendUint32(b, uint32(a.SampleRate))
	b = le.AppendUint32(b, uint32(2*a.SampleRate))
	b = le.AppendUint16(b, 2)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, n)
	return appendPCM(b, a.Samples)
}

func appendPCM(b []byte, samples []float32) []byte {
	for _, s := range samples {
		b = binary.LittleEndian.AppendUint16(b, uint16(int16(max(-1, min(1, s))*32767)))
	}
	return b
}
