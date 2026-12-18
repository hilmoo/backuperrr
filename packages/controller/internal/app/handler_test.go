package app_test

import (
	"log/slog"
	"net/http"
	"testing"

	"backuperrr/controller/internal/app"
	"backuperrr/controller/internal/config"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/notify"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

func testParams(t *testing.T) helper.HandlerParams {
	t.Helper()
	return helper.HandlerParams{
		Logger:   slog.New(slog.DiscardHandler),
		Validate: nil,
		DB:       nil,
		Queries:  nil,
		Config:   config.Config{},
		Notifier: notify.New(),
	}
}

func TestAllServicesWired(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	registered := map[string]bool{}
	for _, n := range app.RegisterConnect(testParams(t), mux) {
		registered[n] = true
	}

	for _, pkg := range []string{"services.controller.v1", "services.agent.v1", "services.worker.v1"} {
		found := false
		protoregistry.GlobalFiles.RangeFilesByPackage(
			protoreflect.FullName(pkg),
			func(fd protoreflect.FileDescriptor) bool {
				services := fd.Services()
				for i := range services.Len() {
					found = true
					name := string(services.Get(i).FullName())
					if !registered[name] {
						t.Errorf("service %s is defined in proto but not wired", name)
					}
				}
				return true
			},
		)
		if !found {
			t.Errorf("no services found in package %s; is it imported?", pkg)
		}
	}
}
