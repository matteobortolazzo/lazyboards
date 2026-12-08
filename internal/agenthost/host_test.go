package agenthost

import "testing"

func TestInHerdr(t *testing.T) {
	for _, tt := range []struct {
		name, tmux, herdrEnv, pane string
		want                       bool
	}{
		{name: "plain terminal"},
		{name: "tmux", tmux: "/tmp/tmux-1000/default,35,0"},
		{name: "Herdr pane including one started from tmux", herdrEnv: "1", pane: "w1:p1", want: true},
		{name: "tmux nested in Herdr", tmux: "/tmp/tmux-1000/default,35,0", herdrEnv: "1", pane: "w1:p1"},
		{name: "Herdr plugin outside pane", herdrEnv: "1"},
		{name: "pane id without managed environment", pane: "w1:p1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TMUX", tt.tmux)
			t.Setenv("HERDR_ENV", tt.herdrEnv)
			t.Setenv("HERDR_PANE_ID", tt.pane)
			if got := InHerdr(); got != tt.want {
				t.Errorf("InHerdr() = %v, want %v", got, tt.want)
			}
		})
	}
}
