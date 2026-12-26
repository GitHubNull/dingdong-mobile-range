// Package buildinfo holds build-time profile flags injected via -ldflags.
package buildinfo

// Mode is overridden with -ldflags "-X dingdong-mobile-range/server/internal/buildinfo.Mode=prod".
var Mode = "dev"

// IsProd reports whether the binary was built as a production release.
func IsProd() bool { return Mode == "prod" }

// Profile returns "prod" or "dev".
func Profile() string {
	if IsProd() {
		return "prod"
	}
	return "dev"
}
