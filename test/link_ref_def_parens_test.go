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
	"testing"

	"github.com/88250/lute"
)

var linkRefDefParensTests = []parseTest{
	{"text after balanced parentheses", "[rust][r]\n\n[r]: https://en.wikipedia.org/wiki/Rust_(programming_language)#History\n", "<p><a href=\"https://en.wikipedia.org/wiki/Rust_(programming_language)#History\">rust</a></p>\n"},
	{"nested parentheses and title", "[r]\n\n[r]: /a(b(c)d)e 't'\n", "<p><a href=\"/a(b(c)d)e\" title=\"t\">r</a></p>\n"},
	{"several pairs", "[r]\n\n[r]: /a(b)(c)\n", "<p><a href=\"/a(b)(c)\">r</a></p>\n"},
	{"escaped parentheses", "[r]\n\n[r]: /a\\)b\\(\n", "<p><a href=\"/a)b(\">r</a></p>\n"},
	{"unclosed parenthesis", "[r]: b(c\n", "<p>[r]: b(c</p>\n"},
	{"unopened parenthesis", "[r]:)\n", "<p>[r]:)</p>\n"},
	{"unclosed angle bracket", "[r]: <b\n", "<p>[r]: &lt;b</p>\n"},
}

func TestLinkRefDefParens(t *testing.T) {
	luteEngine := lute.New()

	for _, test := range linkRefDefParensTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Errorf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}

var linkRefDefParensRoundTripTests = []parseTest{
	{"escaped opening parenthesis", "[r]\n\n[r]: /a\\(b\n", "<p><a href=\"/a(b\">r</a></p>\n"},
	{"escaped closing parenthesis", "[r]\n\n[r]: /a\\)\n", "<p><a href=\"/a)\">r</a></p>\n"},
	{"opening parenthesis in angle brackets", "[r]\n\n[r]: </a(b>\n", "<p><a href=\"/a(b\">r</a></p>\n"},
	{"closing parenthesis in angle brackets", "[r]\n\n[r]: </a)>\n", "<p><a href=\"/a)\">r</a></p>\n"},
	{"wrong order", "[r]\n\n[r]: </a)b(c>\n", "<p><a href=\"/a)b(c\">r</a></p>\n"},
	{"one of two is unmatched", "[r]\n\n[r]: </a(b(c)d>\n", "<p><a href=\"/a(b(c)d\">r</a></p>\n"},
	{"balanced parentheses", "[r]\n\n[r]: /a(b(c)d)e\n", "<p><a href=\"/a(b(c)d)e\">r</a></p>\n"},
}

func TestLinkRefDefParensRoundTrip(t *testing.T) {
	roundTrips := []struct {
		name string
		run  func(markdown string) string
	}{
		{"FormatStr", func(markdown string) string {
			return lute.New().FormatStr("", markdown)
		}},
		{"WYSIWYG", func(markdown string) string {
			luteEngine := lute.New()
			return luteEngine.VditorDOM2Md(luteEngine.Md2VditorDOM(markdown))
		}},
		{"IR", func(markdown string) string {
			luteEngine := lute.New()
			return luteEngine.VditorIRDOM2Md(luteEngine.Md2VditorIRDOM(markdown))
		}},
	}

	for _, test := range linkRefDefParensRoundTripTests {
		if html := lute.New().MarkdownStr(test.name, test.from); test.to != html {
			t.Errorf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q", test.name, test.to, html)
		}
		for _, roundTrip := range roundTrips {
			markdown := test.from
			for i := 1; i <= 2; i++ { // 重复保存后仍需一致
				markdown = roundTrip.run(markdown)
				if html := lute.New().MarkdownStr(test.name, markdown); test.to != html {
					t.Errorf("test case [%s] failed after %d x %s\nexpected\n\t%q\ngot\n\t%q\nmarkdown text\n\t%q", test.name, i, roundTrip.name, test.to, html, markdown)
				}
			}
		}
	}
}
