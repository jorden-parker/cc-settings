package statusline

import "regexp"

var ownCommandPattern = regexp.MustCompile(`(?:^|[\s"'/\\])cc-settings(?:\.exe)?["']?\s+statusline(?:\s|$)`)

func IsOwnCommand(command string) bool {
	return ownCommandPattern.MatchString(command)
}
