package library

import "testing"

func TestDatabaseFileURI(t *testing.T) {
	for _, tc := range []struct{ path, uri string }{
		{"C:/Users/Test User/kaset/library.db", "file:///C:/Users/Test%20User/kaset/library.db"},
		{"/home/test/kaset/library #1.db", "file:///home/test/kaset/library%20%231.db"},
		{"//server/share/kaset/library.db", "file:////server/share/kaset/library.db"},
	} {
		uri := databaseFileURI(tc.path)
		if got := uri.String(); got != tc.uri {
			t.Errorf("URI for %q = %q, want %q", tc.path, got, tc.uri)
		}
	}
}
