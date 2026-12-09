package cloud

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

// No phone number or account token is sent.
func TestPublicConfig(t *testing.T) {
	if os.Getenv("TEST_CN_PUBLIC") != "1" {
		t.Skip("opt-in read-only public configuration check")
	}
	b, e := os.ReadFile("../../.local/android.json")
	if e != nil {
		t.Fatal(e)
	}
	var p Profile
	if e = json.Unmarshal(b, &p); e != nil {
		t.Fatal(e)
	}
	c, e := New(p, "HomerunDing")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.challenge(context.Background()); e != nil {
		t.Fatal(e)
	}
}
