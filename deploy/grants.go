// Package deploy embeds the same database permissions used by Compose releases.
package deploy

import _ "embed"

//go:embed grants.sql
var Grants string
