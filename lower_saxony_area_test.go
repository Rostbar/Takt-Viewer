package main

import "testing"

func TestLowerSaxonyArea(t *testing.T) {
	for _, tc := range []struct {
		name  string
		point Point
		want  bool
	}{
		{"Hannover", Point{52.37649, 9.74107}, true},
		{"Göttingen", Point{51.535667, 9.926211}, true},
		{"Osnabrück", Point{52.272667, 8.059634}, true},
		{"Wolfsburg", Point{52.428642, 10.788193}, true},
		{"Cuxhaven", Point{53.86146, 8.703202}, true},
		{"Borkum", Point{53.58778, 6.663393}, true},
		{"Norderney", Point{53.711742, 7.236531}, true},
		{"Buxtehude", Point{53.470734, 9.690215}, true},
		{"Delmenhorst", Point{53.02401, 8.64935}, true},
		{"Bremen", Point{53.081776, 8.813879}, false},
		{"Bremerhaven", Point{53.534424, 8.597796}, false},
		{"Hamburg", Point{53.551373, 10.00703}, false},
		{"Neuwerk", Point{53.92, 8.499}, false},
		{"Minden", Point{52.289, 8.934}, false},
		{"Berlin", Point{52.525, 13.37}, false},
	} {
		if got := inLowerSaxony(tc.point); got != tc.want {
			t.Errorf("%s: inLowerSaxony = %v, want %v", tc.name, got, tc.want)
		}
	}
}
