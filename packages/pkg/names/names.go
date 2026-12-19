// Package names holds the patterns for names that end up in file paths,
// restic repository URLs, htpasswd lines and shell commands.
package names

import "regexp"

var (
	// AgentPattern keeps agent names valid as a restic repo folder and an htpasswd user.
	AgentPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	SourcePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
)

func ValidAgent(s string) bool { return AgentPattern.MatchString(s) }

func ValidSource(s string) bool { return SourcePattern.MatchString(s) }
