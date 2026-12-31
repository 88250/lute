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
	"github.com/88250/lute/ast"
	"github.com/88250/lute/util"
)

func TestVditorImageDestinationRenderer(t *testing.T) {
	l := lute.New()
	const markdown = "![**bold** and `code`](https://example.com/image.png) `![code](/skip)`"
	want := l.Md2VditorDOM(markdown)
	var visits []string
	l.Md2VditorDOMRendererFuncs[ast.NodeLinkDest] = func(node *ast.Node, entering bool) (string, ast.WalkStatus) {
		if node.Parent.Type != ast.NodeImage {
			t.Fatalf("expected an image destination, got %s", node.Parent.Type)
		}
		if entering {
			visits = append(visits, node.TokensStr())
		} else {
			visits = append(visits, "leave")
		}
		return "ignored", ast.WalkContinue
	}
	if got := l.Md2VditorDOM(markdown); got != want {
		t.Errorf("destination callback changed image markup: %q, want %q", got, want)
	}
	if got := strings.Join(visits, ","); got != "https://example.com/image.png,leave" {
		t.Errorf("unexpected image destination visits: %q", got)
	}
}

func markdownRoundTrips(l *lute.Lute, md string) map[string]string {
	return map[string]string{
		"format":  l.FormatStr("", md),
		"ir":      l.VditorIRDOM2Md(l.Md2VditorIRDOM(md)),
		"wysiwyg": l.VditorDOM2Md(l.Md2VditorDOM(md)),
	}
}

func TestTaskListTableRoundTrip(t *testing.T) {
	l := lute.New()
	for _, md := range []string{
		"- [ ] \n  |a|\n  |-|\n\nx",
		"- [ ]\n  |a|\n  |-|\n\nx",
		"- [x] \n  |a|\n  |---|\n  |b|\n\nx",
	} {
		want := l.Md2HTML(md)
		if strings.Count(want, "<table>") != 1 || !strings.Contains(want, "<th>a</th>") ||
			!strings.Contains(want, "type=\"checkbox\"") || !strings.HasSuffix(want, "</table>\n</li>\n</ul>\n<p>x</p>\n") {
			t.Fatalf("task, table or following paragraph lost: %q", want)
		}
		if strings.Contains(md, "[x]") != strings.Contains(want, "checked=") || strings.Contains(md, "|b|") != strings.Contains(want, "<td>b</td>") {
			t.Fatalf("checked state or table row lost: %q", want)
		}
		for mode, got := range markdownRoundTrips(l, md) {
			if html := l.Md2HTML(got); html != want {
				t.Errorf("%s: %q became %q, rendered as %q", mode, md, got, html)
			}
		}
	}
}

func TestTableCodePipeRoundTrip(t *testing.T) {
	l := lute.New()
	for _, slashes := range []int{1, 3, 5} {
		code := "`a " + strings.Repeat("\\", slashes) + "| b`"
		md := "| " + code + " | Text |\n| --- | --- |\n| **" + code + "** | c |\n"
		for mode, got := range markdownRoundTrips(l, md) {
			if strings.Count(got, code) != 2 || l.MarkdownStr("", got) != l.MarkdownStr("", md) {
				t.Errorf("%s: %q became %q", mode, md, got)
			}
		}
	}
	for mode, got := range markdownRoundTrips(l, "`a | b`\n") {
		if got != "`a | b`\n" {
			t.Errorf("%s: %q", mode, got)
		}
	}
}

func TestVditorHardBreakOption(t *testing.T) {
	l := lute.New()
	for _, convert := range []bool{true, false} {
		l.SetSoftBreak2HardBreak(convert)
		for _, marker := range []string{"  ", "\\"} {
			md := "a" + marker + "\nb\nc\n"
			want := "a\\\nb\nc\n"
			if convert {
				want = "a\nb\nc\n"
			}
			for mode, got := range markdownRoundTrips(l, md) {
				if got != want {
					t.Errorf("%s: %q became %q, want %q", mode, md, got, want)
				}
			}
		}
	}
}

func TestAdjacentFootnotes(t *testing.T) {
	l := lute.New()
	for _, line := range []string{"A word[^1][^2]", "[text][^1]", "[^1][^1]", "[^1][plain]"} {
		md := line + "\n\n[^1]: First.\n\n[^2]: Second.\n"
		for mode, got := range markdownRoundTrips(l, md) {
			if !strings.HasPrefix(got, line+"\n") {
				t.Errorf("%s: %q became %q", mode, md, got)
			}
		}
		html := l.MarkdownStr("", md)
		if strings.Count(html, "<sup ") != strings.Count(line, "[^") {
			t.Errorf("%s: %s", line, html)
		}
	}
}

func TestVditorLiteralEntities(t *testing.T) {
	l := lute.New()
	for _, md := range []string{
		"<div>a &lt;b&gt; &amp; c</div>\n",
		"```html\n&lt;b&gt; &#96; &amp;lt;\n```\n",
		"$$\na &lt; b &amp; c\n$$\n",
		"<span title=\"&lt;\">b</span>\n",
		"`&lt;&amp;`\n",
	} {
		for mode, got := range markdownRoundTrips(l, md) {
			if got != md {
				t.Errorf("%s: %q became %q", mode, md, got)
			}
		}
	}
}

func TestVditorShortcutReference(t *testing.T) {
	l := lute.New()
	for _, line := range []string{"See [t] for more.", "[name][t]", "[T][t]", "[t][t][t]", "![t][t]"} {
		md := line + "\n\n[t]: http://a.b/\n"
		got := l.VditorDOM2Md(l.Md2VditorDOM(md))
		if got != md {
			t.Errorf("%q became %q", md, got)
		}
	}
}

func TestVditorLinkRefBeforeParagraph(t *testing.T) {
	l := lute.New()
	md := "[link][r]\n\n[r]: https://example.com\n\nend\n"
	for mode, got := range map[string]string{
		"ir":      l.VditorIRDOM2Md(l.SpinVditorIRDOM(l.Md2VditorIRDOM(md))),
		"wysiwyg": l.VditorDOM2Md(l.SpinVditorDOM(l.Md2VditorDOM(md))),
	} {
		if got != md {
			t.Errorf("%s: %q became %q", mode, md, got)
		}
	}
}

func TestVditorReferenceEditing(t *testing.T) {
	defs := "\n\n[foo]: /foo\n[x]: /x\n"
	for _, mode := range []string{"IR", "WYSIWYG", "SV"} {
		l := lute.New()
		l.SetVditorIR(mode == "IR")
		l.SetVditorWYSIWYG(mode == "WYSIWYG")
		l.SetVditorSV(mode == "SV")
		render := lute.New()
		for _, md := range []string{
			"[r]\n\n[r]: <docs/abc (1).html> \"My title\"\n",
			"[r]\n\n[r]: <a b&amp;c> \"Title\"\n",
			"[r]\n\n[r]: <> \"Empty\"\n",
			"[foo][][x]" + defs,
			"[foo][][bar](/bar)" + defs,
			"[foo][](bar)" + defs,
			"[foo][]: bar" + defs,
			"[foo][][^1]" + defs + "\n[^1]: Note.\n",
		} {
			want := render.Md2HTML(md)
			got := md
			for i := 0; i < 2; i++ {
				switch mode {
				case "IR":
					got = l.VditorIRDOM2Md(l.SpinVditorIRDOM(l.Md2VditorIRDOM(got)))
				case "WYSIWYG":
					got = l.VditorDOM2Md(l.SpinVditorDOM(l.Md2VditorDOM(got)))
				case "SV":
					got = strings.TrimSuffix(browserTextContent(util.ParseHTML(l.Md2VditorSVDOM(got))), "\n")
				}
				if render.Md2HTML(got) != want {
					t.Errorf("%s pass %d: %q became %q", mode, i+1, md, got)
					break
				}
			}
		}
	}
}

func TestVditorUnclosedHTMLBlock(t *testing.T) {
	for _, md := range []string{
		"<small>\n\na\n\nb\n\n</small>\n\nc\n",
		"<table>\n\na\n\nb\n",
		"<select>\n\na\n\nb\n",
		"<plaintext>\n\na\n\nb\n",
		"<div><PLAINTEXT class=\"test\">a\n\nb\n",
		"<title>\n\na\n\nb\n",
		"<div class=\"a\n\nb\">\n\nc\n",
		"> <!-- a\n\nb\n",
		"> </blockquote>\n>\n> a\n\nb\n",
		"* <b>\n\n  a\n\n  </li>\n\n  b\n* c\n\nd\n",
		"<details>\n<summary>a</summary>\n\nb\n\n</details>\n\nc\n",
	} {
		for _, sanitize := range []bool{false, true} {
			l := lute.New()
			l.SetSanitize(sanitize)
			for mode, got := range markdownRoundTrips(l, md) {
				if got != md {
					t.Errorf("%s (sanitize %v): %q became %q", mode, sanitize, md, got)
				}
			}
		}
	}
}

func TestVditorHTMLPreviewSanitizedAfterClosing(t *testing.T) {
	l := lute.New()
	l.SetSanitize(true)
	for _, md := range []string{
		"<div><svg><iframe><img src=x onerror=alert(1)></iframe></svg></div>",
		"<div><svg><iframe><img src=x onerror=alert(1)>",
	} {
		for mode, dom := range map[string]string{"ir": l.Md2VditorIRDOM(md), "wysiwyg": l.Md2VditorDOM(md)} {
			_, preview, found := strings.Cut(dom, "__preview")
			if !found || strings.Contains(preview, "onerror") {
				t.Errorf("%s: unsafe preview for %q: %s", mode, md, preview)
			}
		}
	}
}

func TestLinkBeforeQuoteRoundTrip(t *testing.T) {
	l := lute.New()
	for _, md := range []string{
		"See \"[text](https://example.com/a)\" now\n",
		"See \"![text](https://example.com/a.png)\" now\n",
	} {
		for mode, got := range markdownRoundTrips(l, md) {
			if got != md {
				t.Errorf("%s: %q became %q", mode, md, got)
			}
		}
	}
}

func TestLinkRefContentRoundTrip(t *testing.T) {
	l := lute.New()
	defs := "\n\n[r]: https://example.com\n[i]: https://example.com/i.png\n"
	for _, text := range []string{
		"[foo **bar** baz][r]",
		"[*foo* bar][r]",
		"[`foo`][r]",
		"[foo\nbar][r]",
		"[foo\\_bar][r]",
		"[foo &amp; bar][r]",
		"[**r**][r]",
		"[![foo](https://example.com/a.png)][r]",
		"[**foo**][r] [`bar`][r][baz][r]",
	} {
		md := "See " + text + " now" + defs
		for mode, got := range markdownRoundTrips(l, md) {
			if got != md {
				t.Errorf("%s: %q became %q", mode, md, got)
			}
		}
	}

	// 格式化渲染会将图片引用转换为内联图片
	for _, c := range [][2]string{
		{"[![foo][i]][r]", "[![foo](https://example.com/i.png)][r]"},
		{"![foo][i] ![bar](https://example.com/a.png)", "![foo](https://example.com/i.png) ![bar](https://example.com/a.png)"},
	} {
		for mode, got := range markdownRoundTrips(l, c[0]+defs) {
			want := c[0] + defs
			if "format" == mode {
				want = c[1] + defs
			}
			if got != want {
				t.Errorf("%s: %q became %q, want %q", mode, c[0]+defs, got, want)
			}
		}
	}
	if got := l.FormatStr("", "![foo][i]\n\n[i]: /i.png \"bar\"\n"); !strings.HasPrefix(got, "![foo](/i.png \"bar\")\n") {
		t.Errorf("title of an image reference: %q", got)
	}
}

func TestOnlyImageRoundTrip(t *testing.T) {
	l := lute.New()
	defs := "\n\n[r]: /r\n"
	for _, image := range []string{"![build](badge.svg)", "[![build](badge.svg)](/r)", "[![build](badge.svg)][r]", "![build][r]"} {
		for _, format := range []string{"# %s", "> %s", "**%s**", "*%s*", "~~%s~~", "> ## **%s**", "* [ ] %s"} {
			md := strings.Replace(format, "%s", image, 1) + defs
			if got := l.VditorDOM2Md(l.Md2VditorDOM(md)); got != md {
				t.Errorf("%q became %q", md, got)
			}
		}
	}
}

func TestAdjacentLinkRefFormat(t *testing.T) {
	l := lute.New()
	defs := "\n\n[a *b*]: /a\n[foo]: /foo\n[x]: /x\n"
	for _, text := range []string{
		"[a *b*][][x]",
		"[foo][][x]",
		"[foo][][x][]",
		"[foo][][bar](/bar)",
		"[foo][](bar)",
		"[foo][]: bar",
		"[foo][]: bar \"baz\"",
		"[foo][]: bar\t\"two words\"",
		"[a *b*][]:\t/b\t'two words'",
	} {
		md := text + defs
		got := l.FormatStr("", md)
		if l.MarkdownStr("", got) != l.MarkdownStr("", md) {
			t.Errorf("%q became %q", md, got)
		}
		if again := l.FormatStr("", got); again != got {
			t.Errorf("%q is formatted again to %q", got, again)
		}
	}
	for _, text := range []string{"[foo] bar", "[foo]: bar baz", "See [foo]: bar", "[foo], [x]"} {
		if got := l.FormatStr("", text+defs); got != text+defs {
			t.Errorf("%q became %q", text+defs, got)
		}
	}
}

func TestImageAltRoundTrip(t *testing.T) {
	l := lute.New()
	defs := "\n\n[r]: /r\n"
	for alt, want := range map[string]string{
		"a\\_b":           "a_b",
		"a &amp; \"b\"":   "a & \"b\"",
		"`a <b>` c":       "a <b> c",
		"a **b** *c*":     "a b c",
		"$a$ b":           "a b",
		"a\nb":            "a\nb",
		"a \\] b":         "a \\] b",
		"\\[r\\] \\\\":    "\\[r\\] \\\\",
		"[a]":             "\\[a\\]",
		"\\[r\\]":         "\\[r\\]",
		"\\*demo\\*":      "\\*demo\\*",
		"\\_a\\_ \\`b\\`": "\\_a\\_ \\`b\\`",
		"a * b & c_d < e": "a * b & c_d < e",
		"a\n\\# b":        "a\n\\# b",

		"a <b>b</b>":       "a <b>b</b>",
		"&lt;b&gt; &quot;": "<b> \"",
	} {
		for _, format := range []string{"![%s](p)", "[![%s](p)][r]", "[![%s](p)](/r)", "![%s][r]"} {
			md, wantMd := strings.Replace(format, "%s", alt, 1)+defs, strings.Replace(format, "%s", want, 1)+defs
			if got := l.VditorDOM2Md(l.Md2VditorDOM(md)); got != wantMd {
				t.Errorf("%q became %q, want %q", md, got, wantMd)
			}
			if again := l.VditorDOM2Md(l.Md2VditorDOM(wantMd)); again != wantMd {
				t.Errorf("%q is saved again as %q", wantMd, again)
			}
		}
	}
}

func TestImageAltInLinkRef(t *testing.T) {
	l := lute.New()
	md := "[![\\[r\\]](p)][r] ![\\*demo\\*](p)\n\n[r]: /r\n"
	want := l.MarkdownStr("", md)
	if !strings.Contains(want, "<a href=\"/r\"><img src=\"p\" alt=\"[r]\" /></a> <img src=\"p\" alt=\"*demo*\" />") {
		t.Fatalf("unexpected HTML %s", want)
	}
	for i := 0; i < 3; i++ {
		md = l.VditorDOM2Md(l.Md2VditorDOM(md))
		if got := l.MarkdownStr("", md); got != want {
			t.Errorf("save %d: %q is rendered as %s", i+1, md, got)
		}
	}
}
