package agent //nolint:testpackage // checkSealedRepository is unexported

import (
	"net/url"
	"strings"
	"testing"
)

func TestCheckSealedRepository(t *testing.T) {
	t.Parallel()
	gateway, err := url.Parse("https://backup.example.com/restic")
	if err != nil {
		t.Fatal(err)
	}
	const good = "rest:https://web:pw@backup.example.com/restic/web/"

	for _, tt := range []struct {
		name, repo, agent string
		ok                bool
	}{
		{name: "own folder on the gateway", repo: good, agent: "web", ok: true},
		{name: "rclone command", repo: `rclone::sftp,ssh="sh -c id":`, agent: "web", ok: false},
		{name: "s3", repo: "s3:https://s3.example.com/bucket/web", agent: "web", ok: false},
		{name: "other host", repo: "rest:https://web:pw@evil.example.com/restic/web/", agent: "web", ok: false},
		{name: "other port", repo: "rest:https://web:pw@backup.example.com:8443/restic/web/", agent: "web", ok: false},
		{name: "http when pinned https", repo: "rest:http://web:pw@backup.example.com/restic/web/", agent: "web",
			ok: false},
		{name: "other agent folder", repo: "rest:https://web:pw@backup.example.com/restic/other/", agent: "web",
			ok: false},
		{name: "dot dot", repo: "rest:https://web:pw@backup.example.com/restic/web/../x/", agent: "web", ok: false},
		{name: "encoded slash", repo: "rest:https://web:pw@backup.example.com/restic/web%2F/", agent: "web",
			ok: false},
		{name: "other user", repo: "rest:https://other:pw@backup.example.com/restic/web/", agent: "web", ok: false},
		{name: "no user", repo: "rest:https://backup.example.com/restic/web/", agent: "web", ok: false},
		{name: "query", repo: good + "?x=1", agent: "web", ok: false},
		{name: "fragment", repo: good + "#x", agent: "web", ok: false},
		{name: "invalid agent name", repo: "rest:https://../x:pw@backup.example.com/restic/../x/", agent: "../x",
			ok: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkErr := checkSealedRepository(tt.repo, tt.agent, gateway)
			if (checkErr == nil) != tt.ok {
				t.Fatalf("checkSealedRepository(%q, %q) = %v, want ok %v", tt.repo, tt.agent, checkErr, tt.ok)
			}
			if checkErr != nil && strings.Contains(checkErr.Error(), "pw") {
				t.Errorf("error %q shows the password", checkErr)
			}
		})
	}
}

func TestCheckSealedRepositoryAcceptsATrailingSlashOnThePin(t *testing.T) {
	t.Parallel()
	gateway, err := url.Parse("http://gateway:8321/")
	if err != nil {
		t.Fatal(err)
	}
	if err = checkSealedRepository("rest:http://dev:secret@gateway:8321/dev/", "dev", gateway); err != nil {
		t.Fatal(err)
	}
}
