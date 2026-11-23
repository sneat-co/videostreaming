package const4videostreaming

import "testing"

func TestPresets(t *testing.T) {
	all := Presets()
	if len(all) != 8 || all[0].ID != DefaultPresetID {
		t.Fatalf("presets %v", all)
	}
	want := []string{"sunrise-soft", "peach-haze", "dawn-linen", "apricot-glow", "sand-dune", "morning-mist", "honey-light", "coral-calm"}
	for i, id := range want {
		if all[i].ID != id || all[i].Title == "" {
			t.Fatalf("preset %d = %+v, want %s", i, all[i], id)
		}
	}
	all[0].ID = "changed"
	if Presets()[0].ID != DefaultPresetID {
		t.Fatal("Presets must return a copy")
	}
	p, ok := PresetByID("coral-calm")
	if !ok || p.LandscapeURL != "https://amastage.tv/assets/stream-backgrounds/coral-calm-landscape.png" ||
		p.PortraitURL != "https://amastage.tv/assets/stream-backgrounds/coral-calm-portrait.png" ||
		p.ThumbURL != "https://amastage.tv/assets/stream-backgrounds/coral-calm-thumb.webp" {
		t.Fatalf("PresetByID %+v %v", p, ok)
	}
	if _, ok := PresetByID("nope"); ok {
		t.Fatal("unknown preset found")
	}
	if ExtensionID != "videostreaming" || SecretPurpose != "videostreaming.stream-key" {
		t.Fatal("names changed")
	}
}
