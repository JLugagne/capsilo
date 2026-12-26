package artefactadapter

import "testing"

func TestParseArtefactRefAcceptsIDsAndLinks(t *testing.T) {
	const id = "0b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b"
	ok := []string{
		id,
		"  " + id + "  ",
		"0B6F1C1E-9A43-4F5E-8F2A-1C2D3E4F5A6B",
		"https://app.example.com/a/" + id,
		"https://app.example.com/a/" + id + "/",
		"https://app.example.com/edit/a/" + id,
		"https://app.example.com/edit/a/" + id + "?tab=code#x",
		"https://" + id + ".u.example.net/t/public/index.html",
		"https://" + id + ".u.example.net:8443/",
		"app.example.com/a/" + id,
	}
	for _, in := range ok {
		got, err := parseArtefactRef(in)
		if err != nil || string(got) != id {
			t.Errorf("parseArtefactRef(%q) = %q, %v; want %s", in, got, err, id)
		}
	}
	bad := []string{
		"",
		"not-an-id",
		"https://app.example.com/",
		"https://app.example.com/folders/" + id,
		"https://app.example.com/a/not-a-uuid",
		"https://evil.example.org/x/" + id,
	}
	for _, in := range bad {
		if got, err := parseArtefactRef(in); err == nil {
			t.Errorf("parseArtefactRef(%q) = %q, want error", in, got)
		}
	}
}
