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

var setextTests = []parseTest{

	{"0", "foo\n---\n", "<h2 id=\"foo\">foo</h2>\n"},
	{"1", "> foo\n> ---\n", "<blockquote>\n<h2 id=\"foo\">foo</h2>\n</blockquote>\n"},
	{"2", "> foo\n> ===\n> bar\n", "<blockquote>\n<h1 id=\"foo\">foo</h1>\n<p>bar</p>\n</blockquote>\n"},
	{"3", "- > foo\n  > ---\n", "<ul>\n<li>\n<blockquote>\n<h2 id=\"foo\">foo</h2>\n</blockquote>\n</li>\n</ul>\n"},
	{"4", "> foo\n---\n", "<blockquote>\n<p>foo</p>\n</blockquote>\n<hr />\n"},
	{"5", "> [a]: /url\n> ---\n", "<blockquote>\n<hr />\n</blockquote>\n"},
	{"6", "> [a]: /url\n> ---\n> [a]\n", "<blockquote>\n<hr />\n<p><a href=\"/url\">a</a></p>\n</blockquote>\n"},
	{"7", "[a]: /url\n---\n[a]\n", "<hr />\n<p><a href=\"/url\">a</a></p>\n"},
	{"8", "> [a]: /url\n> ===\n> [a]\n", "<blockquote>\n<p>===<br />\n<a href=\"/url\">a</a></p>\n</blockquote>\n"},
}

func TestSetext(t *testing.T) {
	luteEngine := lute.New()
	luteEngine.SetHeadingID(true)
	for _, test := range setextTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}

var setextDisableTests = []parseTest {
	{"0", "foo\n---\n", "<p>foo</p>\n<hr />\n"},
}

func TestDisableSetext(t *testing.T) {
	luteEngine := lute.New()
	luteEngine.SetSetext(false)
	for _, test := range setextDisableTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}

func TestSetextAfterLinkRefDefFormat(t *testing.T) {
	luteEngine := lute.New()
	from := "> [a]: /url\n> ---\n>\n> [a]\n"
	if got := luteEngine.FormatStr("", from); from != got {
		t.Fatalf("expected\n\t%q\ngot\n\t%q", from, got)
	}
}
