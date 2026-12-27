// Package embed recognises links to videos and maps of the allowlisted providers and asks a video
// provider for a title and picture (ADR 0031). It only ever asks a fixed address, never one a person typed,
// and never takes HTML from a provider.
package embed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The providers a document may name.
const (
	YouTube = "youtube"
	Vimeo   = "vimeo"
)

const (
	maxLink  = 2048
	maxReply = 64 << 10
	// MaxTitle is the longest title kept, in characters.
	MaxTitle = 300
)

var (
	youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoID   = regexp.MustCompile(`^[0-9]{1,15}$`)
	// vimeoHash opens an unlisted Vimeo video.
	vimeoHash = regexp.MustCompile(`^[0-9a-f]{1,32}$`)
)

// Video names one video, or one map, at a provider.
type Video struct {
	Provider, ID, Hash string
	// Name is the place a map link named; it is only used as a title.
	Name string
}

// Valid reports whether the provider is allowed and the ID and hash have its shape.
func (v Video) Valid() bool {
	switch v.Provider {
	case GoogleMaps, OpenStreetMap:
		return validMap(v)
	case YouTube:
		return youtubeID.MatchString(v.ID) && v.Hash == ""
	case Vimeo:
		return vimeoID.MatchString(v.ID) && (v.Hash == "" || vimeoHash.MatchString(v.Hash))
	}
	return false
}

// URL is the video's or the map's page at its provider.
func (v Video) URL() string {
	if v.IsMap() {
		return mapURL(v)
	}
	if v.Provider == YouTube {
		return "https://www.youtube.com/watch?v=" + v.ID
	}
	if v.Hash != "" {
		return "https://vimeo.com/" + v.ID + "/" + v.Hash
	}
	return "https://vimeo.com/" + v.ID
}

// Parse reads a link as people copy it: watch, short, share and player addresses.
func Parse(link string) (Video, bool) {
	link = strings.TrimSpace(link)
	u, err := url.Parse(link)
	if err != nil || len(link) > maxLink || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return Video{}, false
	}
	path := strings.Split(strings.Trim(u.Path, "/"), "/")
	var v Video
	host := strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(u.Host), "www."), "m.")
	switch host {
	case "openstreetmap.org":
		v = parseOSM(u)
	case "youtu.be":
		v = Video{Provider: YouTube, ID: path[0]}
	case "youtube.com", "youtube-nocookie.com":
		v = Video{Provider: YouTube}
		switch {
		case len(path) == 1 && path[0] == "watch":
			v.ID = u.Query().Get("v")
		case len(path) == 2 && (path[0] == "shorts" || path[0] == "embed" || path[0] == "live"):
			v.ID = path[1]
		}
	case "vimeo.com":
		v = Video{Provider: Vimeo, ID: path[0]}
		if len(path) == 2 {
			v.Hash = path[1]
		}
	case "player.vimeo.com":
		if len(path) == 2 && path[0] == "video" {
			v = Video{Provider: Vimeo, ID: path[1], Hash: u.Query().Get("h")}
		}
	default:
		if googleHost.MatchString(host) {
			v = parseGoogle(u, path)
		}
	}
	return v, v.Valid()
}

// ValidThumbnail reports whether link is a picture on the provider's own image host.
func ValidThumbnail(provider, link string) bool {
	u, err := url.Parse(link)
	if err != nil || len(link) > maxLink || u.Scheme != "https" || u.User != nil {
		return false
	}
	switch provider {
	case YouTube:
		return u.Host == "i.ytimg.com" || u.Host == "img.youtube.com"
	case Vimeo:
		return u.Host == "i.vimeocdn.com"
	}
	return false
}

// Info is what a provider says about a video.
type Info struct {
	Title, Thumbnail string
}

// Lookup asks the video's provider for its title and picture through oEmbed: one request to a fixed
// endpoint, five seconds, 64 KiB, no redirects.
func Lookup(ctx context.Context, client *http.Client, v Video) (Info, error) {
	if v.IsMap() && v.Valid() {
		return Info{Title: mapTitle(v)}, nil
	}
	endpoints := map[string]string{YouTube: "https://www.youtube.com/oembed", Vimeo: "https://vimeo.com/api/oembed.json"}
	if !v.Valid() {
		return Info{}, errors.New("not a video")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	query := url.Values{"url": {v.URL()}, "format": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoints[v.Provider]+"?"+query.Encode(), nil)
	if err != nil {
		return Info{}, fmt.Errorf("ask %s: %w", v.Provider, err)
	}
	once := *client
	once.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := once.Do(req)
	if err != nil {
		return Info{}, fmt.Errorf("ask %s: %w", v.Provider, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Info{}, fmt.Errorf("ask %s: status %d", v.Provider, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil || len(body) > maxReply {
		return Info{}, fmt.Errorf("ask %s: unreadable or too large a reply", v.Provider)
	}
	var reply struct {
		Title     string `json:"title"`
		Thumbnail string `json:"thumbnail_url"`
	}
	if err = json.Unmarshal(body, &reply); err != nil {
		return Info{}, fmt.Errorf("ask %s: %w", v.Provider, err)
	}
	info := Info{Title: reply.Title}
	if title := []rune(info.Title); len(title) > MaxTitle {
		info.Title = string(title[:MaxTitle])
	}
	if ValidThumbnail(v.Provider, reply.Thumbnail) {
		info.Thumbnail = reply.Thumbnail
	}
	return info, nil
}
