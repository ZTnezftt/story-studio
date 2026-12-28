// Package ferry holds public sample data, with no dependency on a model service.
package ferry

import _ "embed"

//go:embed novel.json
var Novel []byte

//go:embed screenplay.json
var Screenplay []byte

//go:embed storyboard.json
var Storyboard []byte
