// Package buildinfo holds values stamped in at build time with
// -ldflags "-X backuperrr/controller/internal/buildinfo.Version=...".
package buildinfo

//nolint:gochecknoglobals // set by the linker
var Version = "dev"
