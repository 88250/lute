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

// A link destination in angle brackets ends at ">", so the ")" after it closes
// the link, even if a space follows (CommonMark 6.3).
var linkPointyDestTests = []parseTest{
	{"link", "[a](<x y>) b\n", "<p><a href=\"x%20y\">a</a> b</p>\n"},
	{"image", "![a](<x y.png>) b\n", "<p><img src=\"x%20y.png\" alt=\"a\" /> b</p>\n"},
	{"emphasis", "[a](<x y>) *b*\n", "<p><a href=\"x%20y\">a</a> <em>b</em></p>\n"},
	{"soft-break", "[a](<x y>)\nb\n", "<p><a href=\"x%20y\">a</a>\nb</p>\n"},
	{"quoted-text", "[a](<x y>) \"b\")\n", "<p><a href=\"x%20y\">a</a> &quot;b&quot;)</p>\n"},
	{"title", "[a](<x)> \"t\") b\n", "<p><a href=\"x)\" title=\"t\">a</a> b</p>\n"},
}

func TestLinkPointyDest(t *testing.T) {
	luteEngine := lute.New()
	luteEngine.RenderOptions.SoftBreak2HardBreak = false
	luteEngine.RenderOptions.AutoSpace = false

	for _, test := range linkPointyDestTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}
