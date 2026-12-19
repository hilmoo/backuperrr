package config_test

import (
	"testing"

	"backuperrr/agent/internal/config"
)

func TestGateway(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, controller, gateway, want string
	}{
		{name: "explicit", controller: "https://c.example.com", gateway: "http://gateway:8321", want: "http://gateway:8321"},
		{name: "derived", controller: "https://backup.example.com/api", gateway: "",
			want: "https://backup.example.com/restic"},
		{name: "derived keeps the port", controller: "http://controller:8080", gateway: "",
			want: "http://controller:8080/restic"},
		{name: "bad scheme", controller: "", gateway: "ftp://gateway", want: ""},
		{name: "no host", controller: "", gateway: "http://", want: ""},
		{name: "user", controller: "", gateway: "http://u:p@gateway", want: ""},
		{name: "query", controller: "", gateway: "http://gateway/?x=1", want: ""},
		{name: "fragment", controller: "", gateway: "http://gateway/#x", want: ""},
		{name: "nothing to derive from", controller: "", gateway: "", want: ""},
		{name: "controller without scheme", controller: "controller:8080", gateway: "", want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var c config.Config
			c.ControllerURL, c.GatewayURL = tt.controller, tt.gateway
			u, err := c.Gateway()
			if tt.want == "" {
				if err == nil {
					t.Fatalf("Gateway() = %s, want an error", u)
				}
				return
			}
			if err != nil || u.String() != tt.want {
				t.Fatalf("Gateway() = %v, %v, want %s", u, err, tt.want)
			}
		})
	}
}
