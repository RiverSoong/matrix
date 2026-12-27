//go:build !darwin

package update

// installedBundlePath only applies to macOS app bundles.
func installedBundlePath() (string, error) { return "", nil }
