package protocol

// Theme contains resolved opaque sRGB colors (0xRRGGBB), without a UI dependency.
// Font size is intentionally owned by each plugin's tool UI.
type Theme struct {
	Dark         bool    `json:"dark"`
	Background   uint32  `json:"background"`
	Surface      uint32  `json:"surface"`
	SurfaceHover uint32  `json:"surfaceHover"`
	Border       uint32  `json:"border"`
	Text         uint32  `json:"text"`
	TextMuted    uint32  `json:"textMuted"`
	Accent       uint32  `json:"accent"`
	AccentText   uint32  `json:"accentText"`
	Danger       uint32  `json:"danger"`
	Inverse      uint32  `json:"inverse"`
	InverseText  uint32  `json:"inverseText"`
	Radius       float32 `json:"radius"`
	Spacing      float32 `json:"spacing"`
	// Optional surface appearance; missing fields keep legacy plugins opaque.
	Opacity     *float32 `json:"opacity,omitempty"`
	Backdrop    string   `json:"backdrop,omitempty"`
	GradientEnd *uint32  `json:"gradientEnd,omitempty"` // top-to-bottom, matching the launcher plate
}

// Equal compares two themes by value, including optional pointer fields.
func (t Theme) Equal(other Theme) bool {
	return t.Dark == other.Dark &&
		t.Background == other.Background &&
		t.Surface == other.Surface &&
		t.SurfaceHover == other.SurfaceHover &&
		t.Border == other.Border &&
		t.Text == other.Text &&
		t.TextMuted == other.TextMuted &&
		t.Accent == other.Accent &&
		t.AccentText == other.AccentText &&
		t.Danger == other.Danger &&
		t.Inverse == other.Inverse &&
		t.InverseText == other.InverseText &&
		t.Radius == other.Radius &&
		t.Spacing == other.Spacing &&
		t.Backdrop == other.Backdrop &&
		equalPtr(t.Opacity, other.Opacity) &&
		equalPtr(t.GradientEnd, other.GradientEnd)
}

// Clone returns a deep copy so pointer fields are never aliased across updates.
func (t Theme) Clone() Theme {
	if t.Opacity != nil {
		v := *t.Opacity
		t.Opacity = &v
	}
	if t.GradientEnd != nil {
		v := *t.GradientEnd
		t.GradientEnd = &v
	}
	return t
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
