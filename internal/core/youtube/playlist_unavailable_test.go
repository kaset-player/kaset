package youtube

import "testing"

func TestPlaylistOmitsUnavailablePlaceholders(t *testing.T) {
	list, err := parsePlaylist("PLexample", []byte(`{"entries":[
		{"id":"aaaaaaaaaaa","title":"First"},
		{"id":"bbbbbbbbbbb","title":"[Deleted video]"},
		{"id":"ccccccccccc","title":" [Private video] "},
		{"id":"ddddddddddd","title":"Last"}
	]}`))
	if err != nil || len(list.Entries) != 2 || list.Entries[0].Title != "First" || list.Entries[1].Title != "Last" {
		t.Fatalf("entries = %+v, error = %v", list.Entries, err)
	}
}
