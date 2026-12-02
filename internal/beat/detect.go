package beat

import (
	"errors"
	"fmt"
	"math"
)

const (
	// MinBPM は検出で探索するテンポの下限。
	MinBPM = 60.0
	// MaxBPM は検出で探索するテンポの上限。
	MaxBPM = 200.0

	// hopSize はオンセット包絡線の 1 フレームあたりのサンプル数。
	// 44.1kHz で約 5.8ms。±1 BPM の精度を出すため細かめにしている。
	hopSize = 256

	// minPeakRatio は自己相関のピークが 0 ラグの値に対して持つべき最小比率。
	// これを下回る（周期性がない）場合は検出失敗とする。
	minPeakRatio = 0.05
)

// ErrNoBeat は音から拍を検出できなかったことを表す。
// 呼び出し側は BPM の手動指定にフォールバックする。
var ErrNoBeat = errors.New("beat not detected")

// DetectBPM はモノラルのサンプル列から推定 BPM と最初の拍の位置（秒）を返す。
//
// 方式：ホップごとの短時間エネルギーの正の差分（オンセット強度）を包絡線とし、
// その自己相関が最大になるラグをテンポとする。オフセットは、そのテンポの周期で
// 包絡線を折り畳んだときに最も強くなる位相から求める。
//
// 限界：テンポが一定の曲を前提とする。倍テンポ・半テンポ（例：70 と 140）は
// 区別できず、探索範囲内で自己相関が高い方を選ぶ。BPM の精度はフレーム間隔
// に依存し、小数点以下は放物線補間による推定値となる。
//
// 無音や周期性のない入力では ErrNoBeat を返す。
func DetectBPM(samples []float64, sampleRate int) (bpm float64, offset float64, err error) {
	if sampleRate <= 0 {
		return 0, 0, fmt.Errorf("invalid sample rate %d: must be positive", sampleRate)
	}
	env := onsetEnvelope(samples)
	frameRate := float64(sampleRate) / hopSize

	minLag := int(math.Floor(frameRate * 60 / MaxBPM))
	maxLag := int(math.Ceil(frameRate * 60 / MinBPM))
	if minLag < 1 {
		minLag = 1
	}
	if len(env) < maxLag*2 {
		return 0, 0, fmt.Errorf("audio too short to detect tempo: %w", ErrNoBeat)
	}

	ac := autocorrelate(env, maxLag+1)
	if ac[0] <= 0 {
		return 0, 0, fmt.Errorf("silent input: %w", ErrNoBeat)
	}

	best := -1
	for lag := minLag; lag <= maxLag; lag++ {
		if best < 0 || ac[lag] > ac[best] {
			best = lag
		}
	}
	if ac[best] < minPeakRatio*ac[0] {
		return 0, 0, fmt.Errorf("no periodicity found: %w", ErrNoBeat)
	}

	// 放物線補間でラグを小数精度にする。
	lag := float64(best)
	if best > minLag && best < maxLag {
		a, b, c := ac[best-1], ac[best], ac[best+1]
		if d := a - 2*b + c; d != 0 {
			lag += 0.5 * (a - c) / d
		}
	}
	bpm = 60 * frameRate / lag

	offset = findOffset(env, lag, frameRate)
	if length := float64(len(samples)) / float64(sampleRate); offset >= length {
		offset = 0
	}
	return bpm, offset, nil
}

// onsetEnvelope はホップごとのエネルギーの正の差分を返す。
func onsetEnvelope(samples []float64) []float64 {
	n := len(samples) / hopSize
	if n < 2 {
		return nil
	}
	energy := make([]float64, n)
	for i := range energy {
		var sum float64
		for _, s := range samples[i*hopSize : (i+1)*hopSize] {
			sum += s * s
		}
		energy[i] = math.Sqrt(sum / hopSize)
	}
	env := make([]float64, n)
	prev := 0.0 // 先頭フレームの直前は無音とみなす
	for i, e := range energy {
		if d := e - prev; d > 0 {
			env[i] = d
		}
		prev = e
	}
	return env
}

// autocorrelate は x の 0..maxLag-1 ラグの自己相関を返す。
func autocorrelate(x []float64, maxLag int) []float64 {
	ac := make([]float64, maxLag)
	for lag := range ac {
		var sum float64
		for i := lag; i < len(x); i++ {
			sum += x[i] * x[i-lag]
		}
		ac[lag] = sum
	}
	return ac
}

// findOffset は周期 lag（フレーム）で包絡線を折り畳み、最も強い位相の時刻（秒）を返す。
func findOffset(env []float64, lag, frameRate float64) float64 {
	period := int(math.Round(lag))
	if period < 1 {
		return 0
	}
	// 整数周期への丸め誤差を避けるため、小数の周期で位相を求める。
	phase := make([]float64, period)
	for i, v := range env {
		if v == 0 {
			continue
		}
		p := int(math.Mod(float64(i), lag))
		if p >= period {
			p = period - 1
		}
		phase[p] += v
	}
	// 周期の端で山が分かれないよう、前後 1 ビンを含む円環上の窓合計が最大の位置を選ぶ。
	bestPhase, bestSum := 0, -1.0
	for p := range phase {
		sum := phase[(p+period-1)%period] + phase[p] + phase[(p+1)%period]
		if sum > bestSum {
			bestPhase, bestSum = p, sum
		}
	}
	// 周期の終端付近は、先頭より少し手前の拍とみなして 0 にする。
	if period-bestPhase <= 2 {
		return 0
	}
	return float64(bestPhase) / frameRate
}
