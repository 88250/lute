// Lute - 一款结构化的 Markdown 引擎，支持 Go 和 JavaScript
// Copyright (c) 2019-present, b3log.org
//
// Lute is licensed under Mulan PSL v2.
// You can use this software according to the terms and conditions of the Mulan PSL v2.
// You may obtain a copy of Mulan PSL v2 at:
//         http://license.coscl.org.cn/MulanPSL2
// THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND, EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT, MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
// See the Mulan PSL v2 for more details.

package test

import (
	"strings"
	"testing"

	"github.com/88250/lute"
	"github.com/88250/lute/html"
	"github.com/88250/lute/util"
)

func TestVditorCalloutRoundTrip(t *testing.T) {
	markdowns := []string{
		"> [!NOTE]\n> Content",
		"> [!TIP] Custom **title**\n> First\n>\n> Second",
		"> [!CUSTOM] ✂️ Custom title\n> * List\n>   > [!WARNING]\n>   > Nested",
		"> [!IMPORTANT] ![callout-icon](<https://example.com/icon.png>) Image\n> Content",
	}

	for _, markdown := range markdowns {
		luteEngine := newVditorCalloutLute()
		expected := luteEngine.Md2HTML(markdown)

		wysiwygDOM := luteEngine.Md2VditorDOM(markdown)
		if strings.Contains(wysiwygDOM, "not found render function") ||
			!strings.Contains(wysiwygDOM, "data-type=\"callout\"") {
			t.Fatalf("unexpected WYSIWYG DOM for %q:\n%s", markdown, wysiwygDOM)
		}
		wysiwygMarkdown := luteEngine.VditorDOM2Md(wysiwygDOM)
		if actual := luteEngine.Md2HTML(wysiwygMarkdown); expected != actual {
			t.Fatalf("WYSIWYG round trip failed for %q\nexpected:\n%s\nactual:\n%s\nmarkdown:\n%s",
				markdown, expected, actual, wysiwygMarkdown)
		}

		irDOM := luteEngine.Md2VditorIRDOM(markdown)
		if strings.Contains(irDOM, "not found render function") || !strings.Contains(irDOM, "data-type=\"callout\"") {
			t.Fatalf("unexpected IR DOM for %q:\n%s", markdown, irDOM)
		}
		irMarkdown := luteEngine.VditorIRDOM2Md(irDOM)
		if actual := luteEngine.Md2HTML(irMarkdown); expected != actual {
			t.Fatalf("IR round trip failed for %q\nexpected:\n%s\nactual:\n%s\nmarkdown:\n%s",
				markdown, expected, actual, irMarkdown)
		}

		svDOM := luteEngine.Md2VditorSVDOM(markdown)
		if strings.Contains(svDOM, "not found render function") || !strings.Contains(svDOM, "[!") {
			t.Fatalf("unexpected SV DOM for %q:\n%s", markdown, svDOM)
		}
		svMarkdown := browserTextContent(util.ParseHTML(svDOM))
		if actual := luteEngine.Md2HTML(svMarkdown); expected != actual {
			t.Fatalf("SV round trip failed for %q\nexpected:\n%s\nactual:\n%s\nDOM:\n%s\nmarkdown:\n%q",
				markdown, expected, actual, svDOM, svMarkdown)
		}
	}
}

func TestVditorCalloutMarkdown(t *testing.T) {
	l := newVditorCalloutLute()
	for _, md := range []string{
		"> [!TIP]\n> One\n",
		"> [!note]\n> One\n",
		"> [!CUSTOM]\n> One\n",
		"> [!NOTE] My title\n> One\n",
		"> [!TIP] Tip\n> One\n",
		"> [!TIP] 💡 Tip\n> One\n",
		"> [!TIP] 💡\n> One\n",
		"> [!TIP] Custom **title**\n> First\n",
		"> [!tip] Title only\n",
		"> [!NOTE]\n",
		"> [!NOTE] ✨ Title\n> One\n",
		"> [!NOTE] [Link](https://example.com)\n> One\n",
		"> [!IMPORTANT] ![callout-icon](<https://example.com/icon.png>) Image\n> One\n",
	} {
		for mode, got := range map[string]string{
			"IR":      l.VditorIRDOM2Md(l.Md2VditorIRDOM(md)),
			"WYSIWYG": l.VditorDOM2Md(l.Md2VditorDOM(md)),
			"SV":      strings.TrimSuffix(browserTextContent(util.ParseHTML(l.Md2VditorSVDOM(md))), "\n"),
			"Format":  l.FormatStr("", md),
		} {
			if got != md {
				t.Errorf("%s: expected %q, got %q", mode, md, got)
			}
		}
	}
}

func TestVditorCalloutEdits(t *testing.T) {
	l := newVditorCalloutLute()
	for _, mode := range []struct {
		name               string
		render, spin, save func(string) string
	}{
		{"IR", l.Md2VditorIRDOM, l.SpinVditorIRDOM, l.VditorIRDOM2Md},
		{"WYSIWYG", l.Md2VditorDOM, l.SpinVditorDOM, l.VditorDOM2Md},
	} {
		for _, md := range []string{"> [!TIP]\n> One\n", "> [!TIP] Tip\n> One\n"} {
			caret := strings.Replace(mode.render(md), "Tip", "T<wbr>ip", 1)
			spun := mode.spin(caret)
			if !strings.Contains(spun, "T<wbr>ip") || mode.save(spun) != md {
				t.Errorf("%s changed callout on caret movement: %q -> %q", mode.name, md, spun)
			}
		}
		multi := "> [!TIP]\n> First\n>\n> Second\n"
		if got := mode.save(mode.spin(mode.render(multi))); got != multi {
			t.Errorf("%s changed body paragraphs: %q", mode.name, got)
		}
		dom := mode.render("> [!TIP]\n> One\n")
		for _, edit := range []struct{ old, replacement, want string }{
			{"One", "Two<wbr>", "> [!TIP]\n> Two\n"},
			{"Tip", "New<wbr>", "> [!TIP] New\n> One\n"},
			{"Tip", "<wbr>", "> [!TIP] 💡\n> One\n"},
			{"[!TIP]", "[!NOTE]", "> [!NOTE]\n> One\n"},
		} {
			edited := strings.Replace(dom, edit.old, edit.replacement, 1)
			if got := mode.save(mode.spin(edited)); got != edit.want {
				t.Errorf("%s: expected %q, got %q", mode.name, edit.want, got)
			}
		}
	}
}

func browserTextContent(node *html.Node) (ret string) {
	if nil == node {
		return
	}
	if html.TextNode == node.Type {
		return node.Data
	}
	for child := node.FirstChild; nil != child; child = child.NextSibling {
		ret += browserTextContent(child)
	}
	return
}

func TestCalloutTypeAttributeEscaping(t *testing.T) {
	luteEngine := newVditorCalloutLute()
	markdown := "> [!\" onclick=\"alert(1)] Title\n> Content"
	blockDOM := luteEngine.Md2BlockDOM(markdown, false)
	for name, output := range map[string]string{
		"HTML":            luteEngine.Md2HTML(markdown),
		"WYSIWYG":         luteEngine.Md2VditorDOM(markdown),
		"IR":              luteEngine.Md2VditorIRDOM(markdown),
		"BlockDOM":        blockDOM,
		"Protyle preview": luteEngine.ProtylePreviewStr("", markdown),
		"Protyle export":  luteEngine.BlockDOM2HTML(blockDOM),
	} {
		if strings.Contains(output, " onclick=\"") {
			t.Fatalf("%s contains an injected event attribute:\n%s", name, output)
		}
	}
}

func newVditorCalloutLute() *lute.Lute {
	luteEngine := lute.New()
	luteEngine.SetCallout(true)
	luteEngine.SetSanitize(true)
	return luteEngine
}
