// Package schemas embeds the Agent Bazaar JSON Schema definitions.
package schemas

import "embed"

// Negotiation contains the negotiation protocol schemas.
//
//go:embed negotiation/v1/*.schema.json
var Negotiation embed.FS
