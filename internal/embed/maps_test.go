package embed

import (
	"context"
	"testing"
)

func TestParse_Maps(t *testing.T) {
	for link, want := range map[string]struct{ provider, id, title, url string }{
		"https://www.google.com/maps/place/Molo+w+Sopocie/@54.4469,18.5717,15z/data=!3m1":      {GoogleMaps, "54.4469,18.5717,15", "Molo w Sopocie", "https://www.google.com/maps?q=54.4469,18.5717&z=15"},
		"https://www.google.pl/maps/@-33.8568,151.2153,17.5z":                                  {GoogleMaps, "-33.8568,151.2153,17", "-33.8568, 151.2153", "https://www.google.com/maps?q=-33.8568,151.2153&z=17"},
		"https://maps.google.com/maps?q=54.4469,18.5717":                                       {GoogleMaps, "54.4469,18.5717,15", "54.4469, 18.5717", "https://www.google.com/maps?q=54.4469,18.5717&z=15"},
		"https://www.google.com/maps/search/?api=1&query=Piotrkowska+1%2C+%C5%81%C3%B3d%C5%BA": {GoogleMaps, "Piotrkowska 1, Łódź", "Piotrkowska 1, Łódź", "https://www.google.com/maps/search/?api=1&query=Piotrkowska+1%2C+%C5%81%C3%B3d%C5%BA"},
		"https://www.openstreetmap.org/#map=16/51.7592/19.4560":                                {OpenStreetMap, "51.7592,19.4560,16", "51.7592, 19.4560", "https://www.openstreetmap.org/?mlat=51.7592&mlon=19.4560#map=16/51.7592/19.4560"},
		"https://www.openstreetmap.org/?mlat=51.7592&mlon=19.4560":                             {OpenStreetMap, "51.7592,19.4560,15", "51.7592, 19.4560", "https://www.openstreetmap.org/?mlat=51.7592&mlon=19.4560#map=15/51.7592/19.4560"},
	} {
		v, ok := Parse(link)
		if !ok || v.Provider != want.provider || v.ID != want.id || v.URL() != want.url {
			t.Errorf("Parse(%q) = %+v %v, url %q; want %s %q %q", link, v, ok, v.URL(), want.provider, want.id, want.url)
			continue
		}
		// A nil client: a map is never asked about.
		info, err := Lookup(context.Background(), nil, v)
		if err != nil || info.Title != want.title || info.Thumbnail != "" {
			t.Errorf("Lookup(%q) = %+v, %v; want title %q", link, info, err, want.title)
		}
	}
	for _, link := range []string{
		"https://maps.app.goo.gl/abc123",                 // a short link would need a request
		"https://www.google.com/search?q=sopot",          // not a map
		"https://evil.example/maps/@54.4469,18.5717,15z", // not a provider
		"https://www.google.com/maps/@94.0,18.5717,15z",  // no such latitude
		"https://www.openstreetmap.org/way/123",          // no coordinates
		"https://www.google.com.evil.example/maps?q=1,2", // host only looks alike
	} {
		if v, ok := Parse(link); ok {
			t.Errorf("Parse(%q) = %+v, want refused", link, v)
		}
	}
}
