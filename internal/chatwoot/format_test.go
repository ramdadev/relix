package chatwoot

import "testing"

func TestToWhatsApp(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                                  "plain",
		"**bold** and *italic*":                  "*bold* and _italic_",
		"***both***":                             "*_both_*",
		"~~old~~ price":                          "~old~ price",
		`2 \* 3 \* 4, snake\_case, C:\dir`:       `2 * 3 * 4, snake_case, C:\dir`,
		"2 * 3 * 4":                              "2 * 3 * 4",
		"[our shop](https://example.com/a)":      "our shop: https://example.com/a",
		"<https://example.com/a_b>":              "https://example.com/a_b",
		"**one**\n**two**":                       "*one*\n*two*",
		"[https://a.example](https://a.example)": "https://a.example",
	} {
		if got := ToWhatsApp(in); got != want {
			t.Errorf("ToWhatsApp(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFromWhatsApp(t *testing.T) {
	for in, want := range map[string]string{
		"*bold* _italic_ ~old~": "**bold** _italic_ ~~old~~",
		"*two words*\n*b*":      "**two words**\n**b**",
		"_*both*_":              "_**both**_",
		"2*3*4 and 2 * 3 * 4":   "2*3*4 and 2 * 3 * 4",
		"* item\n* item":        "* item\n* item",
	} {
		if got := FromWhatsApp(in); got != want {
			t.Errorf("FromWhatsApp(%q) = %q, want %q", in, got, want)
		}
	}
}
