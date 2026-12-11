package market

// Note writes a message about the backend's work to the log, such as "Listed
// 2,000 Minswap transactions". It is exported so main can report Koios
// retries ("Koios is busy, trying again in 15s") the same way.
func (t *Tracker) Note(format string, args ...any) {
	t.log.Printf(format, args...)
}
