//go:build embed_payload

package main

import _ "embed"

//go:embed payload/microcompute.exe
var embeddedPayload []byte
