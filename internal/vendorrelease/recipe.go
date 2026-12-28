package vendorrelease

import "github.com/dector/oir/internal/registry"

type recipe struct {
	json           jsonRecipe
	latestBinaries map[registry.Platform]string // raw binaries with adjacent .sha256 files
	executable     string                       // installed path, relative to the staging directory
}

type jsonRecipe struct {
	manifests map[registry.Platform]string
	query     string
}

var recipes = map[string]recipe{
	"android": {
		executable: "android",
		latestBinaries: map[registry.Platform]string{
			{OS: "linux", Arch: "amd64"}: "https://dl.google.com/android/cli/latest/linux_x86_64/android",
			{OS: "linux", Arch: "arm64"}: "https://dl.google.com/android/cli/latest/linux_arm64/android",
		},
	},
	"flutter": {
		executable: "bin/flutter",
		json: jsonRecipe{
			manifests: map[registry.Platform]string{
				{OS: "linux", Arch: "amd64"}: "https://storage.googleapis.com/flutter_infra_release/releases/releases_linux.json",
			},
			// Older Linux releases without an architecture field were x64 only.
			query: `
. as $manifest
| .releases[]
| select(.channel == "stable")
| select($os == "linux" and $arch == "amd64" and (.dart_sdk_arch // "x64") == "x64")
| select(if $version == "" then .hash == $manifest.current_release.stable else .version == $version end)
| {version, url: ($manifest.base_url + "/" + .archive), sha256}
`,
		},
	},
}
