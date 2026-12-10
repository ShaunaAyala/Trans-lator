// Package addon embeds the WoW addon so Trans-lator.exe can install and update it.
package addon

import "embed"

// FS holds the addon folder (Trans-lator/...).
//
//go:embed Trans-lator
var FS embed.FS
