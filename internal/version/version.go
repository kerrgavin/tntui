// Package version holds the build version, set at link time via:
//
//	go build -ldflags "-X tntui/internal/version.Version=v1.2.3"
package version

// Version is the build version. It is "dev" for unversioned builds.
var Version = "dev"
