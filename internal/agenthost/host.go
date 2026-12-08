// Package agenthost identifies the terminal host that owns the board's pane.
package agenthost

import "os"

// InHerdr reports whether lazyboards is running directly in a Herdr pane.
// Herdr clears an outer tmux's markers when it launches a pane. A tmux
// launched inside that pane can inherit the Herdr markers and sets TMUX.
func InHerdr() bool {
	return os.Getenv("TMUX") == "" && os.Getenv("HERDR_ENV") == "1" && os.Getenv("HERDR_PANE_ID") != ""
}
