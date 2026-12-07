// Package tone synthesizes small PCM WAV test tones used by the local
// debug server, so the whole demo runs without any external assets.
package tone

import (
	"bytes"
	"encoding/binary"
	"math"
)

const (
	sampleRate = 44100
	durationS  = 3
	numSamples = sampleRate * durationS
)

// WAV renders a 16-bit PCM mono WAV file from the provided samples,
// which are expected in the [-1, 1] range.
func WAV(samples []float64) []byte {
	dataBytes := len(samples) * 2
	var buf bytes.Buffer
	buf.Grow(44 + dataBytes)

	put := func(value any) { _ = binary.Write(&buf, binary.LittleEndian, value) }

	buf.WriteString("RIFF")
	put(uint32(36 + dataBytes))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	put(uint32(16))
	put(uint16(1)) // PCM
	put(uint16(1)) // mono
	put(uint32(sampleRate))
	put(uint32(sampleRate * 2))
	put(uint16(2))
	put(uint16(16))

	buf.WriteString("data")
	put(uint32(dataBytes))
	for _, s := range samples {
		clipped := max(-1.0, min(1.0, s))
		put(int16(math.Round(clipped * math.MaxInt16)))
	}
	return buf.Bytes()
}

// Sine renders a loopable sine tone with short edge fades so that
// seamless looping in the audio engine does not click.
func Sine(freqHz float64) []float64 {
	out := make([]float64, numSamples)
	fade := sampleRate / 100 // 10 ms fade in/out
	for i := range out {
		t := float64(i) / sampleRate
		s := math.Sin(2 * math.Pi * freqHz * t)
		out[i] = s * envelope(i, fade)
	}
	return out
}

// TremoloMix renders a two-tone source with amplitude modulation, giving
// it a clearly different timbre from the plain sine source.
func TremoloMix(freqA, freqB, lfoHz float64) []float64 {
	out := make([]float64, numSamples)
	fade := sampleRate / 100
	for i := range out {
		t := float64(i) / sampleRate
		mix := 0.6*math.Sin(2*math.Pi*freqA*t) + 0.4*math.Sin(2*math.Pi*freqB*t)
		lfo := 0.55 + 0.45*math.Sin(2*math.Pi*lfoHz*t)
		out[i] = mix * lfo * envelope(i, fade)
	}
	return out
}

func envelope(i, fade int) float64 {
	switch {
	case i < fade:
		return float64(i) / float64(fade)
	case i > numSamples-fade:
		return float64(numSamples-i) / float64(fade)
	default:
		return 1
	}
}
