package utils

import "testing"

func TestValidateUsername(t *testing.T) {
	for _, ok := range []string{"bob", "manga_lover", "User123"} {
		if err := ValidateUsername(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ab", "has space", "semi;colon", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		if ValidateUsername(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidateEmail(t *testing.T) {
	if err := ValidateEmail("john@example.com"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"john", "john@", "John <john@example.com>", "john@localhost"} {
		if ValidateEmail(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("secret123"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"short1", "onlyletters", "12345678"} {
		if ValidatePassword(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"One Piece":                      "one-piece",
		"Attack on Titan!":               "attack-on-titan",
		"JoJo's Bizarre Adventure":       "jojo-s-bizarre-adventure",
		"  Kaguya-sama: Love Is War  ":   "kaguya-sama-love-is-war",
		"Re:Zero − Starting Life (2014)": "re-zero-starting-life-2014",
		"I Got a New Skill Every Time I Was Exiled and After 100 Different Worlds": "i-got-a-new-skill-every-time-i-was-exiled-and-after-100",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
		if !ValidID(Slugify(in)) {
			t.Errorf("Slugify(%q) is not a valid id", in)
		}
	}
}
