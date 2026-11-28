package application

// plural picks the singular form when n is exactly one and the plural form
// otherwise. Feedback strings spell the count themselves so they keep their
// shape: fmt.Sprintf("%d %s left", n, plural(n, "loan", "loans")).
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
