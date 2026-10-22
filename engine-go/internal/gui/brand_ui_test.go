package gui

import (
	"bytes"
	"strings"
	"testing"

	"dbreporttool/internal/brands"
	"dbreporttool/internal/projects"
)

func TestBrandPresetControlsAreEmbedded(t *testing.T) {
	b, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	for _, want := range []string{"projBrand", "advancedata", "谨捷数据", "sandata", "晟数科技", "projCoverLogo", "projHeaderLogo"} {
		if !strings.Contains(html, want) {
			t.Errorf("brand UI missing %q", want)
		}
	}
}

func TestProjectBrandResolvesEmbeddedAssets(t *testing.T) {
	want, _ := brands.Get("sandata")
	got := toProj(projects.Info{Brand: "sandata"})
	if got.Vendor != "晟数科技" || !bytes.Equal(got.CoverLogo, want.Cover) || !bytes.Equal(got.HeaderLogo, want.Header) {
		t.Fatal("built-in brand was not resolved into report assets")
	}
}
