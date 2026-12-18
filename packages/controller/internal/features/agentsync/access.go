package agentsync

import (
	"proto/services/agent/v1/agentv1connect"

	"backuperrr/controller/internal/helper"
)

//nolint:gochecknoglobals // static policy table
var Access = helper.AccessPolicy{
	agentv1connect.AgentServiceAgentEnrollProcedure: helper.AccessAgent,
	agentv1connect.AgentServiceAgentSyncProcedure:   helper.AccessAgent,
}
