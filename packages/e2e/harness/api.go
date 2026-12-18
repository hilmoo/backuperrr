package harness

import (
	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/pkg/httpx"
)

type API struct {
	Agents    controllerv1connect.AgentServiceClient
	Runs      controllerv1connect.RunServiceClient
	Snapshots controllerv1connect.SnapshotServiceClient
	Alerts    controllerv1connect.AlertServiceClient
	Commands  controllerv1connect.CommandServiceClient
}

// NewAPI talks to baseURL (ending in /api) as admin.
func NewAPI(baseURL, adminToken string) *API {
	c := connect.NewClient(connecthttp.NewTransport(httpx.NewBearerClient(adminToken), baseURL))
	return &API{
		Agents:    controllerv1connect.NewAgentServiceClient(c),
		Runs:      controllerv1connect.NewRunServiceClient(c),
		Snapshots: controllerv1connect.NewSnapshotServiceClient(c),
		Alerts:    controllerv1connect.NewAlertServiceClient(c),
		Commands:  controllerv1connect.NewCommandServiceClient(c),
	}
}
