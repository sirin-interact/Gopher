package random

import "math"

// Log is the natural logarithm rounded to the nearest float64, which is what the JVM's own code for Math.log gives on x86. That of
// Go is off by one bit now and then, enough to move an ore.
//
// With x = m * 2^e and s = (m-1)/(m+1) it is e*ln2 + 2*(s + s^3/3 + s^5/5 + ...), added up in pairs of float64.
func Log(x float64) float64 {
	if !(x > 0) || math.IsInf(x, 1) {
		return math.Log(x)
	}
	m, e := math.Frexp(x)
	if m < math.Sqrt2/2 {
		m *= 2
		e--
	}
	s := divide(pair{m - 1, 0}, sum(m, 1))
	q := times(s, s)

	// The later terms are too small to need a pair.
	rest := 0.0
	for n := 41; n >= 13; n -= 2 {
		rest = float64(rest*q.hi) + 1/float64(n)
	}
	total := times(q, pair{rest, 0})
	for n := 11; n >= 1; n -= 2 {
		total = plus(total, divide(pair{1, 0}, pair{float64(n), 0}))
		if n > 1 {
			total = times(total, q)
		}
	}
	total = times(total, s)
	total = pair{2 * total.hi, 2 * total.lo}
	if e != 0 {
		total = plus(times(ln2, pair{float64(e), 0}), total)
	}
	return total.hi + total.lo
}

// pair is the sum of a float64 and a much smaller one.
type pair struct{ hi, lo float64 }

var ln2 = pair{0x1.62e42fefa39efp-1, 0x1.abc9e3b39803fp-56}

func sum(a, b float64) pair {
	s := a + b
	t := s - a
	return pair{s, (a - (s - t)) + (b - t)}
}

func plus(a, b pair) pair {
	s := sum(a.hi, b.hi)
	s.lo += a.lo + b.lo
	return sum(s.hi, s.lo)
}

func times(a, b pair) pair {
	p := float64(a.hi * b.hi)
	return sum(p, math.FMA(a.hi, b.hi, -p)+(float64(a.hi*b.lo)+float64(a.lo*b.hi)))
}

func divide(a, b pair) pair {
	q := a.hi / b.hi
	p := times(pair{q, 0}, b)
	return sum(q, ((a.hi-p.hi)-p.lo+a.lo)/b.hi)
}
