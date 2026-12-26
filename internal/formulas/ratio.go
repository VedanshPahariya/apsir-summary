package formulas

import (
	"math/big"
	"strings"
)

// Ratio is an exact, nullable rational result. Division by zero yields a
// null Ratio, never 0, NaN or infinity (Section 8.1).
type Ratio struct {
	r *big.Rat // nil = null
}

// Null returns the null Ratio.
func Null() Ratio { return Ratio{} }

// Int returns an exact integer Ratio.
func Int(n int) Ratio { return Ratio{r: new(big.Rat).SetInt64(int64(n))} }

// Div returns num ÷ den, or null when den is 0.
func Div(num, den int) Ratio {
	if den == 0 {
		return Null()
	}
	return Ratio{r: new(big.Rat).SetFrac64(int64(num), int64(den))}
}

// DivRat returns a ÷ b; null when either is null or b is zero.
func DivRat(a, b Ratio) Ratio {
	if a.r == nil || b.r == nil || b.r.Sign() == 0 {
		return Null()
	}
	return Ratio{r: new(big.Rat).Quo(a.r, b.r)}
}

// Sub returns a − b; null when either is null.
func Sub(a, b Ratio) Ratio {
	if a.r == nil || b.r == nil {
		return Null()
	}
	return Ratio{r: new(big.Rat).Sub(a.r, b.r)}
}

// MulInt returns a × n; null stays null.
func MulInt(a Ratio, n int) Ratio {
	if a.r == nil {
		return Null()
	}
	return Ratio{r: new(big.Rat).Mul(a.r, new(big.Rat).SetInt64(int64(n)))}
}

// IsNull reports whether the value is null.
func (a Ratio) IsNull() bool { return a.r == nil }

// Cmp compares two non-null ratios (-1, 0, 1). Null sorts lowest.
func (a Ratio) Cmp(b Ratio) int {
	switch {
	case a.r == nil && b.r == nil:
		return 0
	case a.r == nil:
		return -1
	case b.r == nil:
		return 1
	}
	return a.r.Cmp(b.r)
}

// Rounding is a rounding mode for output.
type Rounding string

// HalfAwayFromZero rounds 2.345 → 2.35 and −2.345 → −2.35.
const HalfAwayFromZero Rounding = "half_away_from_zero"

// Round renders a as a fixed-point decimal string with dp places using mode.
// The result is exact: no float64 is involved. Null returns "".
func Round(a Ratio, dp int, mode Rounding) string {
	if a.r == nil {
		return ""
	}
	_ = mode // only HalfAwayFromZero exists today; the parameter keeps sets explicit.
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(dp)), nil)
	num := new(big.Int).Mul(a.r.Num(), scale)
	den := a.r.Denom()
	neg := num.Sign() < 0
	num.Abs(num)
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	// Half away from zero: round up when 2*rem >= den.
	if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	s := q.String()
	if dp > 0 {
		if len(s) <= dp {
			s = strings.Repeat("0", dp-len(s)+1) + s
		}
		s = s[:len(s)-dp] + "." + s[len(s)-dp:]
	}
	if neg && strings.Trim(s, "0.") != "" {
		s = "-" + s
	}
	return s
}
