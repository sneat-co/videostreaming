package const4videostreaming

// PresetBaseURL is where the built-in backgrounds are served (askstage.tv
// static files, two authored PNGs per preset).
const PresetBaseURL = "https://askstage.tv/assets/stream-backgrounds/"

// DefaultPresetID is the background of a new show and the fallback for a
// deleted custom background.
const DefaultPresetID = "sunrise-soft"

// Preset is one built-in background.
type Preset struct {
	ID           string
	Title        string
	LandscapeURL string // 1920x1080
	PortraitURL  string // 1080x1920
	ThumbURL     string // 320x180 WebP, for pickers
}

var presets = [][2]string{
	{DefaultPresetID, "Sunrise soft"},
	{"peach-haze", "Peach haze"},
	{"dawn-linen", "Dawn linen"},
	{"apricot-glow", "Apricot glow"},
	{"sand-dune", "Sand dune"},
	{"morning-mist", "Morning mist"},
	{"honey-light", "Honey light"},
	{"coral-calm", "Coral calm"},
}

// PresetsAt returns the 8 built-in backgrounds, default first, served under
// base ("" = PresetBaseURL): {base}{id}-landscape.png, -portrait.png and
// -thumb.webp.
func PresetsAt(base string) []Preset {
	if base == "" {
		base = PresetBaseURL
	}
	out := make([]Preset, 0, len(presets))
	for _, p := range presets {
		out = append(out, Preset{ID: p[0], Title: p[1], LandscapeURL: base + p[0] + "-landscape.png", PortraitURL: base + p[0] + "-portrait.png", ThumbURL: base + p[0] + "-thumb.webp"})
	}
	return out
}

// Presets returns the built-in backgrounds at PresetBaseURL.
func Presets() []Preset { return PresetsAt("") }

// PresetByIDAt finds a built-in background served under base.
func PresetByIDAt(base, id string) (Preset, bool) {
	for _, p := range PresetsAt(base) {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// PresetByID finds a built-in background at PresetBaseURL.
func PresetByID(id string) (Preset, bool) { return PresetByIDAt("", id) }
