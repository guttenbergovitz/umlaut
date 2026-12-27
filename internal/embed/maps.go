package embed

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A map is stored like a video: its provider and an ID, which is "latitude,longitude,zoom" or, for
// Google, the words searched for (ADR 0031). Links are only read; no map provider is ever asked.
const (
	GoogleMaps    = "googlemaps"
	OpenStreetMap = "openstreetmap"
)

const (
	maxSearch   = 200
	defaultZoom = "15"
)

var (
	point      = regexp.MustCompile(`^(-?\d{1,2}(?:\.\d{1,16})?),(-?\d{1,3}(?:\.\d{1,16})?),(\d{1,2})$`)
	googleHost = regexp.MustCompile(`^(maps\.)?google\.(com|[a-z]{2}|co\.[a-z]{2}|com\.[a-z]{2})$`)
	// viewport is the "@lat,lng,15z" part of a Google address.
	viewport = regexp.MustCompile(`^@(-?[0-9.]+),(-?[0-9.]+)(?:,(\d{1,2})(?:\.\d+)?z)?`)
)

// IsMap reports whether v is a map rather than a video.
func (v Video) IsMap() bool { return v.Provider == GoogleMaps || v.Provider == OpenStreetMap }

// parsePoint reads "lat,lng,zoom" and checks the ranges.
func parsePoint(id string) (lat, lng, zoom string, ok bool) {
	m := point.FindStringSubmatch(id)
	if m == nil {
		return "", "", "", false
	}
	la, _ := strconv.ParseFloat(m[1], 64)
	ln, _ := strconv.ParseFloat(m[2], 64)
	z, _ := strconv.Atoi(m[3])
	if la < -90 || la > 90 || ln < -180 || ln > 180 || z > 21 {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

func validMap(v Video) bool {
	if v.Hash != "" {
		return false
	}
	if _, _, _, ok := parsePoint(v.ID); ok {
		return true
	}
	// Words to search for; OpenStreetMap links are read by their coordinates only.
	return v.Provider == GoogleMaps && v.ID != "" && utf8.RuneCountInString(v.ID) <= maxSearch &&
		!point.MatchString(v.ID) && strings.IndexFunc(v.ID, unicode.IsControl) < 0
}

func mapURL(v Video) string {
	lat, lng, zoom, ok := parsePoint(v.ID)
	switch {
	case !ok:
		return "https://www.google.com/maps/search/?" + url.Values{"api": {"1"}, "query": {v.ID}}.Encode()
	case v.Provider == GoogleMaps:
		return "https://www.google.com/maps?q=" + lat + "," + lng + "&z=" + zoom
	}
	return "https://www.openstreetmap.org/?mlat=" + lat + "&mlon=" + lng + "#map=" + zoom + "/" + lat + "/" + lng
}

// mapTitle names a map by the place in its link, or by its coordinates.
func mapTitle(v Video) string {
	if v.Name != "" {
		return v.Name
	}
	if lat, lng, _, ok := parsePoint(v.ID); ok {
		return lat + ", " + lng
	}
	return v.ID
}

// pair reads "lat,lng" as a point at the default zoom; anything else is words to search for.
func pair(text string) string {
	if at := strings.ReplaceAll(text, " ", "") + "," + defaultZoom; point.MatchString(at) {
		return at
	}
	return strings.TrimSpace(text)
}

func parseGoogle(u *url.URL, path []string) Video {
	v := Video{Provider: GoogleMaps}
	onMaps := strings.HasPrefix(strings.ToLower(u.Host), "maps.")
	if len(path) == 0 || path[0] != "maps" {
		if onMaps {
			v.ID = pair(u.Query().Get("q"))
		}
		return v
	}
	for i, part := range path[1:] {
		if m := viewport.FindStringSubmatch(part); m != nil {
			zoom := m[3]
			if zoom == "" {
				zoom = defaultZoom
			}
			v.ID = m[1] + "," + m[2] + "," + zoom
			if i >= 2 && path[1] == "place" {
				v.Name = strings.ReplaceAll(path[2], "+", " ")
			}
			return v
		}
	}
	switch {
	case u.Query().Get("query") != "":
		v.ID = pair(u.Query().Get("query"))
	case u.Query().Get("q") != "":
		v.ID = pair(u.Query().Get("q"))
	case len(path) >= 3 && (path[1] == "search" || path[1] == "place"):
		v.ID = pair(strings.ReplaceAll(path[2], "+", " "))
	}
	return v
}

func parseOSM(u *url.URL) Video {
	v := Video{Provider: OpenStreetMap}
	zoom, lat, lng := defaultZoom, "", ""
	if at, ok := strings.CutPrefix(u.Fragment, "map="); ok {
		if parts := strings.Split(strings.SplitN(at, "&", 2)[0], "/"); len(parts) == 3 {
			zoom, lat, lng = parts[0], parts[1], parts[2]
		}
	}
	// A marker is the place meant; the fragment is only where the map was scrolled to.
	if q := u.Query(); q.Get("mlat") != "" && q.Get("mlon") != "" {
		lat, lng = q.Get("mlat"), q.Get("mlon")
	}
	v.ID = lat + "," + lng + "," + zoom
	return v
}
