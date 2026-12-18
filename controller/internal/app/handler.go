package app

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"proto/services/agent/v1/agentv1connect"
	"proto/services/controller/v1/controllerv1connect"
	"proto/services/worker/v1/workerv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/grpcreflect/v2"

	"backuperrr/controller/internal/features/agent"
	"backuperrr/controller/internal/features/alert"
	appfeature "backuperrr/controller/internal/features/app"
	"backuperrr/controller/internal/features/auth"
	"backuperrr/controller/internal/features/health"
	"backuperrr/controller/internal/features/run"
	"backuperrr/controller/internal/features/worker"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/connectx"
)

func Handler(arg helper.HandlerParams) http.Handler {
	api := http.NewServeMux()
	RegisterConnect(arg, api)

	healthMux := http.NewServeMux()
	health.NewHTTP().Register(healthMux)

	web := http.NewServeMux()
	registerFrontend(web)

	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", api))
	mux.Handle("GET /api/health", healthMux)
	mux.Handle("/", web)

	return mux
}

func RegisterConnect(handleArg helper.HandlerParams, mux *http.ServeMux) []string {
	authBundle := auth.Provide(auth.Deps{
		DB:            handleArg.DB,
		Validate:      handleArg.Validate,
		Secret:        handleArg.Config.Secret,
		AdminPassword: handleArg.Config.AdminPassword,
		IsProd:        handleArg.Config.IsProd,
	})
	agentBundle := agent.Provide(agent.Deps{DB: handleArg.DB, Validate: handleArg.Validate})
	appBundle := appfeature.Provide(appfeature.Deps{DB: handleArg.DB, Validate: handleArg.Validate})
	runBundle := run.Provide(run.Deps{DB: handleArg.DB, Validate: handleArg.Validate})
	alertBundle := alert.Provide(alert.Deps{DB: handleArg.DB})
	workerBundle := worker.Provide(worker.Deps{DB: handleArg.DB, Validate: handleArg.Validate})

	var interceptors []connect.ServerInterceptor
	if handleArg.Config.IsProd {
		interceptors = append(interceptors, recoverInterceptor(handleArg.Logger))
	}
	interceptors = append(
		interceptors,
		connectx.ConnectLogger(handleArg.Logger),
		helper.NewAuthInterceptor(
			handleArg,
			authBundle.Svc,
			agentBundle.Svc,
			auth.Access,
			agent.Access,
			worker.Access,
		),
	)

	server := connect.NewServer(interceptors...)
	controllerv1connect.RegisterAuthServiceHandler(server, authBundle.Handler)
	controllerv1connect.RegisterAppServiceHandler(server, appBundle.Handler)
	controllerv1connect.RegisterRunServiceHandler(server, runBundle.Handler)
	controllerv1connect.RegisterAlertServiceHandler(server, alertBundle.Handler)
	agentv1connect.RegisterAgentServiceHandler(server, agentBundle.Handler)
	workerv1connect.RegisterWorkerServiceHandler(server, workerBundle.Handler)
	grpcreflect.Register(server)
	connecthttp.Mount(mux, server)

	return serviceNames(server)
}

func serviceNames(server *connect.Server) []string {
	seen := map[string]bool{}
	var names []string
	for spec := range server.Specs() {
		service, _, _ := strings.Cut(strings.TrimPrefix(spec.Procedure, "/"), "/")
		if !seen[service] {
			seen[service] = true
			names = append(names, service)
		}
	}
	return names
}

func recoverInterceptor(logger *slog.Logger) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) (err error) {
			defer func() {
				panicValue := recover()
				if panicValue == nil {
					return
				}
				if panicValue == http.ErrAbortHandler { //nolint:errorlint // sentinel panic value, not an error chain
					panic(panicValue)
				}
				logger.ErrorContext(ctx, "connect handler panic", "procedure", spec.Procedure, "panic", panicValue)
				err = connect.NewError(connect.CodeInternal, "internal error")
			}()
			return next(ctx, spec, stream)
		}
	}
}
