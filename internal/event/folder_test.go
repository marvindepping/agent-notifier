package event

import "testing"

func TestFolder(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/Users/ana/shop", "shop"},
		{"/a/b/", "b"},
		{"//a//b//", "b"},
		{"shop", "shop"},
		{`C:\work\shop`, "shop"},
		{`C:\work\shop\`, "shop"},
		{`C:/work\shop`, "shop"},
		{`/home/ana\shop/`, "shop"},
		{`\\server\share`, "share"},
		{"/Users/ana/Größe Projekt", "Größe Projekt"},
		{"", ""},
		{"/", ""},
		{`\`, ""},
		{`\\`, ""},
		{`/\/`, ""},
		{"C:", ""},
		{`C:\`, ""},
		{"d:/", ""},
	}
	for _, c := range cases {
		if got := Folder(c.in); got != c.want {
			t.Errorf("Folder(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
