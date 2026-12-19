package agent

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"backuperrr/pkg/names"
)

// checkSealedRepository accepts only the agent's own folder on the pinned gateway, logged in
// as the agent. Errors never include the password.
func checkSealedRepository(repo, agent string, gateway *url.URL) error {
	if !names.ValidAgent(agent) {
		return fmt.Errorf("agent name %q is not a valid agent name", agent)
	}
	rest, ok := strings.CutPrefix(repo, "rest:")
	if !ok {
		return errors.New("repository is not a rest: repository")
	}
	u, err := url.Parse(rest)
	if err != nil {
		return errors.New("repository is not a valid URL")
	}
	if u.Scheme != gateway.Scheme || u.Host != gateway.Host {
		return fmt.Errorf("repository %s is not on the gateway %s", u.Redacted(), gateway.Redacted())
	}
	if want := strings.TrimRight(gateway.Path, "/") + "/" + agent + "/"; u.Path != want || u.RawPath != "" {
		return fmt.Errorf("repository %s: path must be %s", u.Redacted(), want)
	}
	if u.User.Username() != agent {
		return fmt.Errorf("repository %s: user must be %s", u.Redacted(), agent)
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return fmt.Errorf("repository %s must not have a query or fragment", u.Redacted())
	}
	return nil
}
