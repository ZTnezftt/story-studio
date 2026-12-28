// Package fixture holds public sample data, with no dependency on a model service.
package fixture

import _ "embed"

//go:embed novel.json
var Novel []byte

//go:embed screenplay.json
var Screenplay []byte

//go:embed storyboard.json
var Storyboard []byte
