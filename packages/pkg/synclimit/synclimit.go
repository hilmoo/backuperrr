// Package synclimit bounds what one agent sync may carry.
package synclimit

const (
	MaxRuns            = 50
	MaxCommandResults  = 50
	MaxConfigJSONBytes = 64 << 10
	MaxReportTextBytes = 8 << 10
)
