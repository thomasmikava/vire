package webassets

import "embed"

//go:embed site/assets/flow.css site/assets/flow.js site/assets/review-dom.js
var sharedReviewAssets embed.FS

// ReadSharedReviewAsset reads the same assets that GitHub Pages serves.
func ReadSharedReviewAsset(name string) ([]byte, error) {
	return sharedReviewAssets.ReadFile("site/assets/" + name)
}
