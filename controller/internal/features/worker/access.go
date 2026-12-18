package worker

import (
	"proto/services/worker/v1/workerv1connect"

	"backuperrr/controller/internal/helper"
)

//nolint:gochecknoglobals // static policy table
var Access = helper.AccessPolicy{
	workerv1connect.WorkerServiceWorkerReportProcedure: helper.AccessWorker,
}
