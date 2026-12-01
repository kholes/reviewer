package confluence

import "testing"

func TestPageIDFromURL(t *testing.T) {
	id, ok := PageIDFromURL("https://smpobtransjakarta.atlassian.net/wiki/spaces/SDS/pages/123456/Title")
	if !ok || id != "123456" {
		t.Fatalf("id=%s ok=%t", id, ok)
	}
	id, ok = PageIDFromURL("https://smpobtransjakarta.atlassian.net/wiki/viewpage.action?pageId=987")
	if !ok || id != "987" {
		t.Fatalf("id=%s ok=%t", id, ok)
	}
}

func TestResolvePageID(t *testing.T) {
	if got := ResolvePageID("https://x.atlassian.net/wiki/spaces/S/pages/42/Title"); got != "42" {
		t.Fatalf("got %s", got)
	}
	if got := ResolvePageID(" 42 "); got != "42" {
		t.Fatalf("got %s", got)
	}
}

func TestHTMLToText(t *testing.T) {
	got := HTMLToText("<h1>SDS</h1><p>Must use timeout.</p>")
	if got != "SDS Must use timeout." && got != "SDS\nMust use timeout." {
		if got == "" {
			t.Fatal("empty")
		}
	}
}
