// Package v4 names the saved card and per-shot records shared by the
// production catalog and the media readiness check.
package v4

const (
	Element = "element-v4"
	ShotUse = "shot-use-v4"
)

func ElementID(key string) string  { return "assets/" + Element + "/" + key + ".json" }
func ShotUseID(shot string) string { return "assets/" + ShotUse + "/s-" + shot + ".json" }
