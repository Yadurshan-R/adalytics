package market

import (
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode"

	"cardano-analytics/internal/koios"
)

// scaled turns an amount in the smallest unit into whole units, e.g.
// 1,500,000 lovelace with 6 decimals is 1.5 ADA.
func scaled(n *big.Int, decimals int) float64 {
	d := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	f, _ := new(big.Rat).SetFrac(n, d).Float64()
	return f
}

// plural returns "s" unless n is 1, for log messages like "2 swaps".
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// FormatADA shows a price with 4 significant digits, e.g. ₳0.002657.
func FormatADA(v float64) string {
	if v <= 0 {
		return "₳0"
	}
	if v >= 1 {
		return fmt.Sprintf("₳%.4f", v)
	}
	decimals := 3 - int(math.Floor(math.Log10(v)))
	return fmt.Sprintf("₳%.*f", decimals, v)
}

// change describes a price move for the log, e.g. "▲ 2.10%".
func change(prev, now float64) string {
	switch {
	case prev == 0:
		return ""
	case now > prev:
		return fmt.Sprintf("▲ %.2f%%", (now/prev-1)*100)
	case now < prev:
		return fmt.Sprintf("▼ %.2f%%", (1-now/prev)*100)
	default:
		return "= 0.00%"
	}
}

// group formats a number as 1,977,518.
func group(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// assetLabel is how the other side of a token/token trade is shown: the
// ticker of a tracked token, else the asset name when it is readable text,
// else the start of its policy ID.
func assetLabel(a koios.Asset, s *tokenState) string {
	if s != nil {
		return s.token.Ticker
	}
	if b, err := hex.DecodeString(a.AssetName); err == nil && len(b) > 0 {
		// CIP-68 fungible tokens start with the 4-byte label 0014df10.
		if len(b) > 4 && strings.HasPrefix(a.AssetName, "0014df10") {
			b = b[4:]
		}
		ok := true
		for _, r := range string(b) {
			if !unicode.IsPrint(r) || r > unicode.MaxASCII {
				ok = false
				break
			}
		}
		if ok {
			return string(b)
		}
	}
	if len(a.PolicyID) >= 8 {
		return a.PolicyID[:8]
	}
	return a.PolicyID
}
