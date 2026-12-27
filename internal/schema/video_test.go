package schema

import "testing"

func TestVideoField_HoldsOneVideoOfAnAllowedProvider(t *testing.T) {
	model, err := Load([]byte(`
collections:
  films:
    fields:
      trailer: {type: video}
      page:
        type: blocks
        repeatable: true
        blocks:
          film:
            fields:
              clip: {type: video}
`))
	if err != nil {
		t.Fatal(err)
	}
	f := model.Collections["films"].Fields["trailer"]
	for name, v := range map[string]any{
		"full":     map[string]any{"provider": "youtube", "id": "dQw4w9WgXcQ", "title": "A film", "thumbnail": "https://i.ytimg.com/vi/x/hq.jpg"},
		"unlisted": map[string]any{"provider": "vimeo", "id": "1", "hash": "ab12"},
	} {
		if msg := checkValue(f, v); msg != "" {
			t.Errorf("%s refused: %s", name, msg)
		}
	}
	for name, v := range map[string]any{
		"address":   "https://youtu.be/dQw4w9WgXcQ",
		"map":       map[string]any{"provider": "googlemaps", "id": "Sopot"},
		"id":        map[string]any{"provider": "youtube", "id": "x"},
		"extra":     map[string]any{"provider": "vimeo", "id": "1", "html": "<iframe>"},
		"number":    map[string]any{"provider": "vimeo", "id": 1},
		"thumbnail": map[string]any{"provider": "vimeo", "id": "1", "thumbnail": "https://tracker.example/p.gif"},
	} {
		if msg := checkValue(f, v); msg == "" {
			t.Errorf("%s accepted", name)
		}
	}
}
