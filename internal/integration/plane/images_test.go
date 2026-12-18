package plane

import "testing"

func TestRichTextKeepsImages(t *testing.T) {
	cases := []struct {
		name, stripped, html, want string
	}{
		{"no image keeps the stripped text", "fix it", "<p>fix <b>it</b></p>", "fix it"},
		{"no stripped text reads the html", "", "<p>fix it</p>", "fix it"},
		{"editor image is an asset", "see below",
			`<p>see below</p><image-component src="7f0c-asset" width="300" id="x"></image-component>`,
			"see below\n![image](asset:7f0c-asset)"},
		{"full url stays a url", "shot",
			`<p>shot</p><img src="https://cdn.example.com/a.png?x=1&amp;y=2" alt="a">`,
			"shot\n![image](https://cdn.example.com/a.png?x=1&y=2)"},
		{"relative url needs a sign-in", "",
			`<p><img src="/api/assets/v2/a.png"></p>`,
			"![image](asset:/api/assets/v2/a.png)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := richText(c.stripped, c.html); got != c.want {
				t.Fatalf("richText = %q, want %q", got, c.want)
			}
		})
	}
}
