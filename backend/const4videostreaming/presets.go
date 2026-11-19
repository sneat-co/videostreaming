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
}

func preset(id, title string) Preset {
	return Preset{
		ID:           id,
		Title:        title,
		LandscapeURL: PresetBaseURL + id + "-landscape.png",
		PortraitURL:  PresetBaseURL + id + "-portrait.png",
	}
}

var presets = []Preset{
	preset(DefaultPresetID, "Sunrise soft"),
	preset("peach-haze", "Peach haze"),
	preset("dawn-linen", "Dawn linen"),
	preset("apricot-glow", "Apricot glow"),
	preset("sand-dune", "Sand dune"),
	preset("morning-mist", "Morning mist"),
	preset("honey-light", "Honey light"),
	preset("coral-calm", "Coral calm"),
}

// Presets returns a copy of the 8 built-in backgrounds, default first.
func Presets() []Preset {
	return append([]Preset(nil), presets...)
}

// PresetByID finds a built-in background.
func PresetByID(id string) (Preset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}
