package admin

// SetTitleLimit lowers the number of titles read for a test and returns the undo.
func SetTitleLimit(n int) func() {
	was := titleLimit
	titleLimit = n
	return func() { titleLimit = was }
}
