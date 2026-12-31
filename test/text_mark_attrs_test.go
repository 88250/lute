package test

import (
	"strings"
	"testing"

	"github.com/88250/lute"
	"github.com/88250/lute/render"
)

func TestTextMarkAttributeEscaping(t *testing.T) {
	l := lute.New()
	l.SetHTMLTag2TextMark(true)
	l.SetProtyleWYSIWYG(true)
	tree := l.BlockDOM2Tree(`<div data-type="NodeParagraph" class="p"><div contenteditable="true"><span data-type="mark">text</span></div></div>`)
	mark := tree.Root.FirstChild.FirstChild
	const raw = `a"&<b>`
	const escaped = `a&quot;&amp;&lt;b&gt;`
	mark.TextMarkType = "block-ref " + raw
	mark.TextMarkBlockRefSubtype = raw
	mark.TextMarkBlockRefID = raw
	mark.TextMarkFlashcardOcclusionID = raw
	opts, parseOpts := l.RenderOptions, l.ParseOptions
	for name, out := range map[string]string{
		"editor":  string(render.NewProtyleRenderer(tree, opts, parseOpts).Render()),
		"format":  string(render.NewFormatRenderer(tree, opts, parseOpts).Render()),
		"html":    l.Tree2HTML(tree, opts, parseOpts),
		"preview": l.ProtylePreview(tree, opts, parseOpts),
		"export":  string(render.NewProtyleExportRenderer(tree, opts, parseOpts).Render()),
	} {
		for _, attr := range []string{`data-type="block-ref ` + escaped + `"`, `data-id="` + escaped + `"`, `data-subtype="` + escaped + `"`} {
			if !strings.Contains(out, attr) {
				t.Errorf("%s: missing %s in %s", name, attr, out)
			}
		}
		if (name == "editor" || name == "format") && !strings.Contains(out, `data-occlusion-id="`+escaped+`"`) {
			t.Errorf("%s: unexpected occlusion ID in %s", name, out)
		}
	}
	mark.TextMarkTextContent = ""
	if out := l.RenderNodeBlockDOM(tree.Root.FirstChild); !strings.Contains(out, ">"+escaped+"</span>") {
		t.Errorf("unexpected reference fallback: %s", out)
	}
}
