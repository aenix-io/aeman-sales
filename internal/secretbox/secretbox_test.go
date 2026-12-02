package secretbox

import (
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	b, err := New("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := b.Seal("1//refresh-token-value")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "refresh-token-value") || !strings.HasPrefix(sealed, "v1:") {
		t.Fatalf("the sealed form never shows the secret: %q", sealed)
	}
	again, _ := b.Seal("1//refresh-token-value")
	if again == sealed {
		t.Fatal("every seal has its own nonce")
	}
	got, err := b.Open(sealed)
	if err != nil || got != "1//refresh-token-value" {
		t.Fatalf("open: %q %v", got, err)
	}
}

func TestWrongKeyAndTampering(t *testing.T) {
	a, _ := New("a passphrase that is long enough to use")
	b, _ := New("another passphrase, long enough as well")
	sealed, _ := a.Seal("secret-value")
	if _, err := b.Open(sealed); err == nil {
		t.Fatal("another key does not open it")
	}
	if _, err := a.Open(sealed[:len(sealed)-2] + "AA"); err == nil {
		t.Fatal("a tampered box does not open")
	}
	for _, bad := range []string{"", "v1:", "v2:abc", "plain"} {
		_, err := a.Open(bad)
		if err == nil {
			t.Fatalf("%q must not open", bad)
		}
		if strings.Contains(err.Error(), "secret-value") {
			t.Fatal("an error never quotes the secret")
		}
	}
}

func TestKeys(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Fatal("no key is an error")
	}
	if _, err := New("short"); err == nil {
		t.Fatal("a short passphrase is refused")
	}
	var nilBox *Box
	if _, err := nilBox.Seal("x"); err == nil {
		t.Fatal("a nil box refuses to seal")
	}
}
