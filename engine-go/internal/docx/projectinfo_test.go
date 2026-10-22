package docx

import (
	"bytes"
	"os"
	"testing"

	"dbreporttool/internal/brands"
)

func TestApplyProjectInfoReplacesCoverAndHeaderSeparately(t *testing.T) {
	coverDrawing := `<w:p><w:r><w:drawing><wp:inline><wp:extent cx="2000000" cy="1000000"/><a:graphic><a:xfrm><a:ext cx="2000000" cy="1000000"/></a:xfrm><a:blip r:embed="rId7"/></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	headerDrawing := `<w:hdr><w:p><w:r><w:drawing><wp:inline><wp:extent cx="3000000" cy="600000"/><a:graphic><a:xfrm><a:ext cx="3000000" cy="600000"/></a:xfrm><a:blip r:embed="rId1"/></a:graphic></wp:inline></w:drawing></w:r></w:p></w:hdr>`
	d := &Document{
		Order: []string{"word/document.xml", "word/header1.xml", "word/media/image1.png", "word/media/image2.png"},
		Files: map[string][]byte{
			"word/document.xml":            []byte(`<w:document><w:body>` + coverDrawing + `</w:body></w:document>`),
			"word/_rels/document.xml.rels": []byte(`<Relationships><Relationship Id="rId7" Type="image" Target="media/image2.png"/></Relationships>`),
			"word/header1.xml":             []byte(headerDrawing),
			"word/_rels/header1.xml.rels":  []byte(`<Relationships><Relationship Id="rId1" Type="image" Target="media/image1.png"/></Relationships>`),
			"word/media/image1.png":        []byte("old header"),
			"word/media/image2.png":        []byte("old cover"),
		},
	}
	adv, _ := brands.Get("advancedata")
	san, _ := brands.Get("sandata")
	d.ApplyProjectInfo(ProjectInfo{CoverLogo: adv.Cover, HeaderLogo: san.Header})
	if !bytes.Equal(d.Files["word/media/image2.png"], adv.Cover) {
		t.Fatal("cover image was not replaced with cover asset")
	}
	if !bytes.Equal(d.Files["word/media/image1.png"], san.Header) {
		t.Fatal("header image was not replaced with header asset")
	}
	if bytes.Equal(d.Files["word/media/image1.png"], adv.Cover) {
		t.Fatal("cover and header assets were cross-wired")
	}
}

func TestBrandReplacementOnTemplateWhenConfigured(t *testing.T) {
	template := os.Getenv("DBRT_BRAND_TEMPLATE")
	if template == "" {
		t.Skip("DBRT_BRAND_TEMPLATE is not set")
	}
	d, err := Open(template)
	if err != nil {
		t.Fatal(err)
	}
	san, _ := brands.Get("sandata")
	d.ApplyProjectInfo(ProjectInfo{CoverLogo: san.Cover, HeaderLogo: san.Header})
	coverTarget := firstImageTarget(d.Files["word/document.xml"], d.Files["word/_rels/document.xml.rels"])
	if coverTarget == "" || !bytes.Equal(d.Files[coverTarget], san.Cover) {
		t.Fatalf("template cover was not replaced; target=%q", coverTarget)
	}
	headerTarget := firstImageTarget(d.Files["word/header1.xml"], d.Files["word/_rels/header1.xml.rels"])
	if headerTarget == "" || !bytes.Equal(d.Files[headerTarget], san.Header) {
		t.Fatalf("template header was not replaced; target=%q", headerTarget)
	}
}

func firstImageTarget(part, rels []byte) string {
	m := embedRidRe.FindSubmatch(part)
	if m == nil {
		return ""
	}
	target := targetOfRid(rels, string(m[1]))
	if target == "" {
		return ""
	}
	return pathForTest(target)
}

func pathForTest(target string) string {
	return "word/" + target
}
