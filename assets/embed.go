package assets

import "embed"

//go:embed helper-icons/manifest.json helper-icons/*/*.webp
var HelperIcons embed.FS
