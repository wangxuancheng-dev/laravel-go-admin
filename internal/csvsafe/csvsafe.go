// Package csvsafe neutralises spreadsheet formulas in exported CSV cells.
package csvsafe

import "strings"

// Row returns cells ready for a CSV export. Logs hold text that visitors
// control (emails typed at login, user agents, paths), and a spreadsheet runs
// a cell starting with = + - @ as a formula, so those get a leading quote.
func Row(cells ...string) []string {
	out := make([]string, len(cells))
	for i, cell := range cells {
		if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
			cell = "'" + cell
		}
		out[i] = cell
	}
	return out
}
