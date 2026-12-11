package market

import "strings"

// missingTxs lists the transactions on a token's Minswap V2 ADA pool since
// unix time cut that were never read. Each transaction spends the pool
// output the one before it left, so when a state's input (before) is not the
// previous state's output, a transaction in between is missing: the one that
// created that input, whose hash the input names. Its swaps are not counted.
func missingTxs(history []poolState, cut int64) []string {
	var out []string
	for i := 1; i < len(history); i++ {
		st, prev := history[i], history[i-1]
		if st.before == nil || st.pool.LastSwap.Unix() < cut || st.before.UTxO == prev.pool.UTxO {
			continue
		}
		hash, _, _ := strings.Cut(st.before.UTxO, "#")
		out = append(out, hash)
	}
	return out
}
