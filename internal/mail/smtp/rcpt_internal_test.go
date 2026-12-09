package smtp

import "testing"

func TestRcptAddress_bareAddressForTheServer(t *testing.T) {
	for in, want := range map[string]string{
		"ivan@example.com":                      "ivan@example.com",
		" ivan@example.com ":                    "ivan@example.com",
		"Ivan Petrov <ivan.petrov@example.com>": "ivan.petrov@example.com",
		`"Doe, Carl" <carl@z.io>`:               "carl@z.io",
		"Иван Петров <i@x.bg>":                  "i@x.bg",
		"<only@angle.io>":                       "only@angle.io",
		"not an address":                        "not an address", // the server says what is wrong with it
	} {
		if got := rcptAddress(in); got != want {
			t.Errorf("rcptAddress(%q) = %q, want %q", in, got, want)
		}
	}
}
