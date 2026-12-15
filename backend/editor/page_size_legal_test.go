package editor

import (
	"testing"

	"interim-registers/render"
)

// The editor model accepts Legal and Foolscap and passes size and orientation
// to the renderer; an invalid size is rejected.
func TestModelPageSizeLegalAndFoolscap(t *testing.T) {
	for _, tc := range []struct {
		size, o, want string
		w, h          float64
	}{
		{"Legal", "landscape", render.LegalLandscape.Name, 1008, 612},
		{"Legal", "portrait", render.LegalPortrait.Name, 612, 1008},
		{"Foolscap", "landscape", render.FoolscapLandscape.Name, 936, 612},
		{"Foolscap", "portrait", render.FoolscapPortrait.Name, 612, 936},
	} {
		s := GovLayoutPage{Size: tc.size, Orientation: tc.o}.Setup()
		if err := s.Validate(); err != nil {
			t.Errorf("model size %q rejected: %v", tc.size, err)
		}
		sz, ok := s.FixedPaper("")
		if !ok || sz.Name != tc.want || sz.W != tc.w || sz.H != tc.h {
			t.Errorf("model %s %s: got %+v fixed=%v", tc.size, tc.o, sz, ok)
		}
	}
	for _, size := range []string{"auto", "A4", "A3"} {
		if err := (GovLayoutPage{Size: size, Orientation: "landscape"}).Setup().Validate(); err != nil {
			t.Errorf("model size %q rejected: %v", size, err)
		}
	}
	for _, size := range []string{"B5", "legal", "Letter"} {
		if err := (GovLayoutPage{Size: size, Orientation: "landscape"}).Setup().Validate(); err == nil {
			t.Errorf("model accepted invalid size %q", size)
		}
	}
}
