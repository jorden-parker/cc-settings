package statusline

import "testing"

func TestOwnCommandRecognisesOnlyThisProgramsStatusLine(t *testing.T) {
	own := []string{
		"cc-settings statusline",
		"/Users/me/.local/bin/cc-settings statusline --padding 2",
		`"/Users/me/My Tools/cc-settings" statusline`,
		`C:\Tools\cc-settings.exe statusline`,
	}
	for _, command := range own {
		if !IsOwnCommand(command) {
			t.Errorf("%q should be recognised", command)
		}
	}
	foreign := []string{
		"",
		"~/.claude/statusline.sh",
		"my-cc-settings statusline",
		"cc-settings-wrapper statusline",
		"cc-settings update",
		"echo cc-settings; statusline-pro",
	}
	for _, command := range foreign {
		if IsOwnCommand(command) {
			t.Errorf("%q belongs to something else", command)
		}
	}
}
