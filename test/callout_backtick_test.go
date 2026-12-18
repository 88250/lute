package test

import (
	"github.com/88250/lute"
	"strings"
	"testing"
)

func TestCalloutBacktickInput(t *testing.T) {
	l := lute.New()
	l.SetTextMark(true)
	l.SetCallout(true)
	l.SetKramdownIAL(true)
	l.SetSpin(true)
	l.SetProtyleWYSIWYG(true)
	for _, tc := range []struct{ title, want string }{
		{"`<wbr>", "`<wbr>"},
		{"Note `<wbr>", "Note `<wbr>"},
		{"Note ``<wbr>", "Note ``<wbr>"},
		{"Note `code`<wbr>", "Note <span data-type=\"code\">code</span><wbr>"},
		{"Note <span data-type=\"code\">code</span>`<wbr>", "Note <span data-type=\"code\">code</span>`<wbr>"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			dom := "<div data-type=\"NodeCallout\" data-subtype=\"NOTE\" class=\"callout\"><div class=\"callout-info\"><span class=\"callout-icon\">✏️</span><span class=\"callout-title\" contenteditable=\"true\">" + tc.title + "</span></div><div class=\"callout-content\"><div data-type=\"NodeParagraph\"><div contenteditable=\"true\">body</div></div></div></div>"
			got := l.SpinBlockDOM(dom)
			got = strings.NewReplacer("\u200b", "", "\u2060", "").Replace(got)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("%s\nMD: %s", got, l.BlockDOM2Md(dom))
			}
		})
	}
}

func TestTitleOnlyCallout(t *testing.T) {
	l := lute.New()
	l.SetCallout(true)
	l.SetKramdownIAL(true)
	l.SetProtyleWYSIWYG(true)
	l.SetTextMark(true)
	for _, md := range []string{"> [!TIP] Title", "> [!tip] Title-only callout", "> [!NOTE]", "> [!custom] **Bold**"} {
		dom := l.Md2BlockDOM(md, false)
		if strings.HasPrefix(md, "> [!tip]") && !strings.Contains(dom, "💡") {
			t.Fatalf("missing tip icon: %s", dom)
		}
		for _, got := range []string{dom, l.SpinBlockDOM(dom), l.Md2BlockDOM(l.BlockDOM2StdMd(dom), false)} {
			if !strings.Contains(got, `data-type="NodeCallout"`) || !strings.Contains(got, `<div class="callout-content"></div>`) {
				t.Fatalf("%q: %s, markdown: %s", md, got, l.BlockDOM2StdMd(dom))
			}
		}
	}
	for _, md := range []string{"> [!link](https://example.com)", "> [![alt](img.png)](url)", "> [!]"} {
		if dom := l.Md2BlockDOM(md, false); !strings.Contains(dom, `data-type="NodeBlockquote"`) {
			t.Fatalf("%q: %s", md, dom)
		}
	}
	const id = "20261218090000-abc1234"
	dom := l.Md2BlockDOM("> [!TIP] Title", false)
	dom = strings.Replace(dom, `<div class="callout-content">`, `<div class="callout-content"><div data-node-id="`+id+`" data-type="NodeParagraph" class="p" custom-test="preserve"><div contenteditable="true"></div></div>`, 1)
	if got := l.SpinBlockDOM(dom); !strings.Contains(got, id) || !strings.Contains(got, `custom-test="preserve"`) {
		t.Fatalf("lost empty paragraph: %s, md %q", got, l.BlockDOM2Md(dom))
	}
}
