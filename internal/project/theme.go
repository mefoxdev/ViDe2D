package project

import (
	"github.com/mefoxdev/vide-formats/uispec"
)

// UnmarshalTheme parses and validates a theme document (format version 7,
// "type": "theme"; see docs/ui.md, section 6).
func UnmarshalTheme(data []byte) (*uispec.Theme, error) { return uispec.ParseTheme(data) }

// MarshalTheme serializes a theme document.
func MarshalTheme(t *uispec.Theme) ([]byte, error) { return uispec.MarshalTheme(t) }

// IsThemeDoc reports whether the document declares the type "theme", so that a
// loader can tell it from a scene without parsing everything.
func IsThemeDoc(data []byte) bool { return uispec.IsThemeDoc(data) }
