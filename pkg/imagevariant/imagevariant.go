// Package imagevariant tells which StashBooru Docker image is running.
//
// The default Docker image is "slim": it leaves out numpy and onnxruntime
// (about 210 MB unpacked). The "-full" image includes them for the local
// EVA02 related-content index and the Camie tagger.
package imagevariant

import (
	"fmt"
	"os"
	"strings"
)

// EnvVar is set by the Docker images to "slim" or "full".
const EnvVar = "STASHBOORU_IMAGE_VARIANT"

// IsSlim reports whether this server runs in the slim Docker image.
func IsSlim() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(EnvVar)), "slim")
}

// MissingAIRuntime returns a clear error for a local worker that needs the
// AI runtime, or nil when it may start.
func MissingAIRuntime(feature string) error {
	if !IsSlim() {
		return nil
	}
	return fmt.Errorf("%s needs numpy and onnxruntime, which the slim StashBooru Docker image leaves out. "+
		"Use the -full image instead (for example ghcr.io/dusky-dev/stashbooru:latest-full), or use a remote worker", feature)
}
