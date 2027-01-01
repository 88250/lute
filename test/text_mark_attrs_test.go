package test

import (
	"strings"
	"testing"

	"github.com/88250/lute"
	"github.com/88250/lute/ast"
	"github.com/88250/lute/parse"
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

func renderDocumentHTML(l *lute.Lute, tree *parse.Tree) map[string]string {
	opts, parseOpts := l.RenderOptions, l.ParseOptions
	standard := render.NewHtmlRenderer(tree, opts, parseOpts)
	standard.SetTextMarkStandardTag()
	return map[string]string{
		"editor":   string(render.NewProtyleRenderer(tree, opts, parseOpts).Render()),
		"html":     l.Tree2HTML(tree, opts, parseOpts),
		"standard": string(standard.Render()),
		"export":   string(render.NewProtyleExportRenderer(tree, opts, parseOpts).Render()),
		"docx":     string(render.NewProtyleExportDocxRenderer(tree, opts, parseOpts).Render()),
		"preview":  l.ProtylePreview(tree, opts, parseOpts),
	}
}

func TestTextMarkHTMLContent(t *testing.T) {
	l := newCalloutLute()
	tree := parse.Parse("", []byte("text"), l.ParseOptions)
	mark := tree.Root.FirstChild.FirstChild
	mark.Type = ast.NodeTextMark
	for _, typ := range []string{"strong", "code", "a", "inline-memo", "inline-math"} {
		mark.TextMarkType = typ
		mark.TextMarkTextContent = "<label> &lt;value&gt; &amp;"
		mark.TextMarkAHref = `path"one`
		mark.TextMarkATitle = `title"two`
		mark.TextMarkInlineMathContent = `x"y<z>`
		mark.TextMarkInlineMemoContent = ""
		if "inline-memo" == typ {
			mark.TextMarkInlineMemoContent = "A&amp;B <memo>"
		}
		for name, out := range renderDocumentHTML(l, tree) {
			if "inline-math" != typ && !strings.Contains(out, "&lt;label&gt; &lt;value&gt; &amp;") {
				t.Errorf("%s %s: unexpected text %s", name, typ, out)
			}
			switch typ {
			case "a":
				quote := "&quot;"
				if "editor" == name {
					quote = "&amp;quot;"
				}
				if !strings.Contains(out, "path"+quote+"one") || !strings.Contains(out, "title"+quote+"two") {
					t.Errorf("%s: unexpected link %s", name, out)
				}
			case "inline-memo":
				want := "A&amp;B &lt;memo&gt;"
				if "editor" == name {
					want = "A&amp;amp;B &lt;memo&gt;"
				}
				if !strings.Contains(out, want) {
					t.Errorf("%s: unexpected memo %s", name, out)
				}
			case "inline-math":
				switch name {
				case "editor":
					if !strings.Contains(out, `data-content="x&amp;quot;y<z>"`) {
						t.Errorf("%s: unexpected math %s", name, out)
					}
				case "standard", "docx":
					if !strings.Contains(out, `x"y&lt;z&gt;`) {
						t.Errorf("%s: unexpected math %s", name, out)
					}
				default:
					if !strings.Contains(out, `data-content="x&quot;y&lt;z&gt;"`) {
						t.Errorf("%s: unexpected math %s", name, out)
					}
				}
			}
		}
	}
}

func TestTextMarkHTMLTableBreak(t *testing.T) {
	l := newCalloutLute()
	tree := parse.Parse("", []byte("| Title |\n| --- |\n| text |"), l.ParseOptions)
	mark := tree.Root.FirstChild.LastChild.FirstChild.FirstChild
	if nil == mark || !mark.ParentIs(ast.NodeTableCell) {
		t.Fatal("expected text inside a table cell")
	}
	mark.Type = ast.NodeTextMark
	mark.TextMarkType = "code"
	mark.TextMarkTextContent = "<br />\nA|B"
	for name, out := range renderDocumentHTML(l, tree) {
		if !strings.Contains(out, "&lt;br /&gt;<br />A&#124;B") {
			t.Errorf("%s: unexpected cell %s", name, out)
		}
	}
}

func TestCalloutHTMLContent(t *testing.T) {
	for _, wysiwyg := range []bool{true, false} {
		l := newCalloutLute()
		l.SetProtyleWYSIWYG(wysiwyg)
		tree := parse.Parse("", []byte("> [!NOTE] Title\n> Content"), l.ParseOptions)
		callout := tree.Root.FirstChild
		callout.CalloutIcon = "<icon>"
		callout.CalloutTitle = "**Title** <label> &amp; `<code>`"
		for name, out := range renderDocumentHTML(l, tree) {
			for _, want := range []string{"&lt;icon&gt;", "Title", "&lt;label&gt;", "&lt;code&gt;"} {
				if !strings.Contains(out, want) || strings.Contains(out, "**Title**") || strings.Contains(out, "&amp;amp;") {
					t.Errorf("%s (wysiwyg=%v): unexpected callout %s", name, wysiwyg, out)
					break
				}
			}
		}
	}
}

func TestInlineMemoHTMLFormatting(t *testing.T) {
	l := newCalloutLute()
	tree := parse.Parse("", []byte("text"), l.ParseOptions)
	mark := tree.Root.FirstChild.FirstChild
	mark.Type = ast.NodeTextMark
	mark.TextMarkType = "inline-memo"
	mark.TextMarkTextContent = "笔记"
	for input, want := range map[string]string{
		`<b class="extra">bold</b><br><i>text</i>`:           "<b>bold</b><br><i>text</i>",
		`<a href="https://example.org/" id="extra">link</a>`: `<a href="https://example.org/">link</a>`,
		"<b>unfinished":     "&lt;b&gt;unfinished",
		"</sup>":            "&lt;/sup&gt;",
		"vector<T> &amp; x": "vector&lt;T&gt; &amp; x",
	} {
		mark.TextMarkInlineMemoContent = input
		for name, out := range renderDocumentHTML(l, tree) {
			if name != "editor" && !strings.Contains(out, "<sup>（"+want+"）</sup>") {
				t.Errorf("%s: unexpected memo %s", name, out)
			}
		}
	}
}
