package brands

import "testing"

func TestBuiltInPresetsContainCoverAndHeaderPNGs(t *testing.T) {
	for _, id := range []string{"advancedata", "sandata"} {
		p, ok := Get(id)
		if !ok {
			t.Fatalf("missing preset %q", id)
		}
		for kind, data := range map[string][]byte{"cover": p.Cover, "header": p.Header} {
			if len(data) < 100 || len(data) < 8 || string(data[1:4]) != "PNG" {
				t.Fatalf("%s %s is not an embedded PNG", id, kind)
			}
		}
	}
}
