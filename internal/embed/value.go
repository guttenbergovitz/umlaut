package embed

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

// FromValue reads and checks a stored video or map: the provider, the ID and hash, and the title and
// picture the provider gave. It takes nothing else, never HTML or an address.
func FromValue(value map[string]any) (Video, error) {
	text := map[string]string{}
	for key, v := range value {
		s, ok := v.(string)
		if !ok || !slices.Contains([]string{"provider", "id", "hash", "title", "thumbnail"}, key) {
			return Video{}, fmt.Errorf("%s: not a text property of a video", key)
		}
		text[key] = s
	}
	video := Video{Provider: text["provider"], ID: text["id"], Hash: text["hash"]}
	if !video.Valid() {
		return Video{}, errors.New("not a video or map of an allowed provider")
	}
	if utf8.RuneCountInString(text["title"]) > MaxTitle {
		return Video{}, fmt.Errorf("title longer than %d characters", MaxTitle)
	}
	if thumbnail, has := text["thumbnail"]; has && !ValidThumbnail(video.Provider, thumbnail) {
		return Video{}, errors.New("thumbnail not on the provider's image host")
	}
	return video, nil
}
