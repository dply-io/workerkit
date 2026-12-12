// Package bridge embeds bridge.js, the Worker that exposes its own bindings over HTTP to apps that
// can't run in workerd (PHP, Rails, scripts). A host deploys it as-is; see the header of bridge.js.
package bridge

import _ "embed"

// Script is bridge.js: one ES module, no imports.
//
//go:embed bridge.js
var Script string
