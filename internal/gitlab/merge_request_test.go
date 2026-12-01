package gitlab

import "testing"

func TestParseMRRef(t *testing.T) {
	ref, err := ParseMRRef("https://repo.transjakarta.co.id/smpob/tije-smpob-api/-/merge_requests/128")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Host != "https://repo.transjakarta.co.id" {
		t.Fatalf("host=%s", ref.Host)
	}
	if ref.Project != "smpob/tije-smpob-api" {
		t.Fatalf("project=%s", ref.Project)
	}
	if ref.IID != 128 {
		t.Fatalf("iid=%d", ref.IID)
	}
}

func TestParseMRRefNestedGroup(t *testing.T) {
	ref, err := ParseMRRef("https://gitlab.com/group/sub/proj/-/merge_requests/4/diffs")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Project != "group/sub/proj" {
		t.Fatalf("project=%s", ref.Project)
	}
	if ref.IID != 4 {
		t.Fatalf("iid=%d", ref.IID)
	}
}

func TestParseMRRefInvalid(t *testing.T) {
	if _, err := ParseMRRef("https://example.com/not-an-mr"); err == nil {
		t.Fatal("expected error")
	}
}

func TestSanitizeToken(t *testing.T) {
	got := sanitizeToken(`  "abc"  `)
	if got != "abc" {
		t.Fatalf("got %q", got)
	}
	got = sanitizeToken("Bearer xyz")
	if got != "xyz" {
		t.Fatalf("got %q", got)
	}
}
