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
