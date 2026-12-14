package pdavoice

// The effect chain is ported from the legacy branch of 32Kallies/SnPdaVoice (MIT).
// Models with an effect mix run it on each spoken piece and blend it with the
// clean voice, which makes the German voice sound closer to the in-game PDA.

import "math"

const (
	effectPitch = -0.23 // semitones, wet path only
	effectGain  = 0.7
	effectPeak  = 0.95
	tailKeep    = 0.04 // seconds kept after the voice ends
	tailFade    = 0.04
)

// Phases of the original's random.Random(0), so the same text gives the same audio.
var flangusPhases = []float64{0.8444218515250481, 0.7579544029403025, 0.420571580830845,
	0.25891675029296335, 0.5112747213686085, 0.4049341374504143, 0.7837985890347726,
	0.30331272607892745, 0.4765969541523558, 0.5833820394550312, 0.9081128851953352}

type band struct{ freq, gainDB, q float64 }

var (
	eqPre  = []band{{90, 1.5, 1}, {200, 0.2, 1}, {500, 0.8, 1}, {1500, 1.5, 1}, {5000, 1.5, 1}}
	eqPost = []band{{90, 1.2, 1}, {200, 0.3, 1}, {500, 1.0, 1}, {8000, 1.3, 1}}
)

// postProcess applies a model's tone filter and effect mix to one spoken piece.
func postProcess(x []float32, rate int, m *Model) []float32 {
	s := make([]float64, len(x))
	for i, v := range x {
		s[i] = float64(v)
	}
	if len(m.ToneFilter) > 0 {
		s = normalize(convolve(s, m.ToneFilter), effectPeak)
	}
	if m.EffectMix > 0 {
		s = blend(s, effectChain(s, float64(rate)), float64(m.EffectMix), rate)
		s = trimTail(s, rate)
	}
	out := make([]float32, len(s))
	for i, v := range s {
		out[i] = float32(v)
	}
	return out
}

// convolve applies a linear-phase FIR filter, keeping length and alignment.
func convolve(x []float64, h []float32) []float64 {
	out := make([]float64, len(x))
	half := len(h) / 2
	for i := range x {
		var acc float64
		lo := max(0, i+half-len(x)+1)
		hi := min(len(h), i+half+1)
		for k := lo; k < hi; k++ {
			acc += float64(h[k]) * x[i+half-k]
		}
		out[i] = acc
	}
	return out
}

func peak(x []float64) float64 {
	p := 0.0
	for _, v := range x {
		p = max(p, math.Abs(v))
	}
	return p
}

func normalize(x []float64, to float64) []float64 {
	if p := peak(x); p > 0 {
		for i := range x {
			x[i] *= to / p
		}
	}
	return x
}

// effectChain returns the processed (wet) signal, mixed to mono, peak 0.95.
func effectChain(x []float64, rate float64) []float64 {
	x = resample(x, math.Pow(2, effectPitch/12))
	lead, tail := int(rate)/20, int(rate)*3/4
	s := make([]float64, lead+len(x)+tail)
	for i, v := range x {
		s[lead+i] = v * effectGain
	}
	s = equalizer(s, eqPre, rate)
	l, r := s, s
	for _, d := range []float64{2.5, 1.7} {
		l, r = flanger(l, r, d, 7, 0.3, 0.3, 2.1, -3.2, 0.24, rate)
	}
	ph := flangusPhases
	l, r = flangus(l, r, 4, 0.35, 0.3, 4.7, 0.1, -0.375, 0.9, 0.5, 0.3, ph[0:4], rate)
	l, r = flangus(l, r, 5, 0.4, 0.4, 3.5, 0.2, 0.375, 0.8, 0.5, 0.3, ph[4:9], rate)
	l, r = flangus(l, r, 2, 0.1, 0.2, 1, 0.1, 0.375, 0.9, -0.5, 0.1, ph[9:11], rate)
	l, r = chorus(l, r, rate)
	l, r = equalizer(l, eqPost, rate), equalizer(r, eqPost, rate)
	m := make([]float64, len(l))
	for i := range l {
		m[i] = (l[i] + r[i]) / 2
	}
	return normalize(m, effectPeak)
}

// blend mixes the clean voice (delayed by the chain's lead-in) with the wet signal.
func blend(dry, wet []float64, amount float64, rate int) []float64 {
	lead := rate / 20
	d := make([]float64, len(wet))
	for i, v := range dry {
		if lead+i < len(d) {
			d[lead+i] = v
		}
	}
	dp, wp := peak(d), peak(wet)
	for i := range wet {
		dv := 0.0
		if dp > 0 {
			dv = d[i] / dp * effectPeak * wp
		}
		wet[i] = amount*wet[i] + (1-amount)*dv
	}
	return normalize(wet, effectPeak)
}

// trimTail cuts the effect tail shortly after the voice ends, with a short fade.
func trimTail(x []float64, rate int) []float64 {
	thr := peak(x) * 0.01
	end := len(x) - 1
	for end > 0 && math.Abs(x[end]) <= thr {
		end--
	}
	n := min(len(x), end+int(tailKeep*float64(rate)))
	x = x[:n]
	f := min(n, int(tailFade*float64(rate)))
	for i := 0; i < f; i++ {
		x[n-f+i] *= 1 - float64(i)/float64(f-1)
	}
	return x
}

// resample is cubic resampling; step > 1 shortens and raises pitch.
func resample(x []float64, step float64) []float64 {
	last := len(x) - 1
	out := make([]float64, 0, int(float64(len(x))/step)+1)
	for pos := 0.0; pos < float64(last); pos += step {
		i := int(pos)
		t := pos - float64(i)
		a, b, c, d := x[max(0, i-1)], x[i], x[i+1], x[min(last, i+2)]
		a0 := d - c - a + b
		out = append(out, a0*t*t*t+(a-b-a0)*t*t+(c-a)*t+b)
	}
	return out
}

func equalizer(x []float64, bands []band, rate float64) []float64 {
	for _, bd := range bands {
		amp := math.Pow(10, bd.gainDB/40)
		w := 2 * math.Pi * bd.freq / rate
		alpha := math.Sin(w) / (2 * bd.q)
		a0 := 1 + alpha/amp
		b0, b1, b2 := (1+alpha*amp)/a0, -2*math.Cos(w)/a0, (1-alpha*amp)/a0
		a2 := (1 - alpha/amp) / a0
		var z1, z2 float64
		out := make([]float64, len(x))
		for i, s := range x {
			y := b0*s + z1
			z1 = b1*s - b1*y + z2
			z2 = b2*s - a2*y
			out[i] = y
		}
		x = out
	}
	return x
}

func flanger(left, right []float64, depth, baseMS, spread, crossMix, dryDB, wetDB, feedback, rate float64) ([]float64, []float64) {
	size := int(rate) / 2
	dry, wet := math.Pow(10, dryDB/20), math.Pow(10, wetDB/20)
	var taps [2]float64
	for k, p := range []float64{0, math.Mod(spread, 1)} {
		taps[k] = max(1, baseMS+depth*math.Sin(2*math.Pi*p)) * rate / 1000
	}
	bufs := [2][]float64{make([]float64, size), make([]float64, size)}
	outL, outR := make([]float64, len(left)), make([]float64, len(left))
	for n := range left {
		w := n % size
		var del [2]float64
		for k := range 2 {
			pos := math.Mod(float64(w)-taps[k], float64(size))
			if pos < 0 {
				pos += float64(size)
			}
			i := int(pos)
			f := pos - float64(i)
			del[k] = bufs[k][i%size]*(1-f) + bufs[k][(i+1)%size]*f
		}
		outL[n] = left[n]*dry + del[0]*wet
		outR[n] = right[n]*dry + del[1]*wet
		bufs[0][w] = left[n] + del[1]*feedback*crossMix
		bufs[1][w] = right[n] + del[0]*feedback*crossMix
	}
	return outL, outR
}

func flangus(left, right []float64, order int, depth, speed, delay, spread, cross, dry, wet, feedback float64, phases []float64, rate float64) ([]float64, []float64) {
	size := int(rate * 50 / 1000)
	depthMS := min(max(depth, 0.1), 50)
	baseMS := min(max(delay, 1), 50)
	type voice struct {
		l, r       []float64
		phase, inc float64
	}
	voices := make([]voice, order)
	for v := range voices {
		variation := spread * (float64(v)/float64(max(order-1, 1)) - 0.5) * 2
		hz := min(max(speed*(1+variation), 0.05), 2)
		voices[v] = voice{make([]float64, size), make([]float64, size), phases[v], hz / rate}
	}
	fb := cross * feedback
	outL, outR := make([]float64, len(left)), make([]float64, len(left))
	for n := range left {
		w := n % size
		var sumL, sumR float64
		for _, v := range voices {
			ms := baseMS + depthMS*math.Sin(2*math.Pi*(v.phase+v.inc*float64(n+1)))
			tap := int(rate * min(max(ms, 1), 50) / 1000)
			i := ((w-min(tap, size-1))%size + size) % size
			wl, wr := v.l[i], v.r[i]
			v.l[w] = left[n] + wr*fb
			v.r[w] = right[n] + wl*fb
			sumL += wl
			sumR += wr
		}
		outL[n] = min(max(left[n]*dry+sumL/float64(order)*wet, -1), 1)
		outR[n] = min(max(right[n]*dry+sumR/float64(order)*wet, -1), 1)
	}
	return outL, outR
}

func chorus(left, right []float64, rate float64) ([]float64, []float64) {
	const delayMS, dry, wet, cutoff = 5.0, 0.8, 0.2, 353.0
	size := int(rate)
	tap := int(rate * delayMS / 1000)
	dt := 1 / rate
	k := dt / (1/(2*math.Pi*cutoff) + dt)
	bl, br := make([]float64, size), make([]float64, size)
	var fl, fr float64
	outL, outR := make([]float64, len(left)), make([]float64, len(left))
	for n := range left {
		w := n % size
		i := ((w-tap)%size + size) % size
		dl, dr := bl[i], br[i]
		fl += k * (dr - fl)
		fr += k * (dl - fr)
		bl[w] = left[n] + fl*0.3
		br[w] = right[n] + fr*0.3
		outL[n] = dry*left[n] + wet*dl
		outR[n] = dry*right[n] + wet*dr
	}
	return outL, outR
}
