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

var mathTests = []parseTest{
	{"indented single-line math followed by an image", " $$ \\boldsymbol{F}_{1}=-\\boldsymbol{F}_{2} $$ \n\n![Diagram](assets/figure.jpg)\n\n$$y$$\n", "<div class=\"language-math\">\\boldsymbol{F}_{1}=-\\boldsymbol{F}_{2} </div>\n<p><img src=\"assets/figure.jpg\" alt=\"Diagram\" /></p>\n<div class=\"language-math\">y</div>\n"},
	{"three-space-indented multiline math", "   $$\n   x+y\n   $$\n\ntext\n", "<div class=\"language-math\">x+y</div>\n<p>text</p>\n"},

	{"14", "$ $\n", "<p>$ $</p>\n"},

	// 解析问题 10$ https://github.com/88250/lute/issues/1
	{"解析问题 10$", "10$\n", "<p>10$</p>\n"},

	{"13", "$$a^2 + b^2 = \\color{red}c^2$$\n## foo\n", "<div class=\"language-math\">a^2 + b^2 = \\color{red}c^2</div>\n<h2 id=\"foo\">foo</h2>\n"},
	{"12", "$$\n", "<div class=\"language-math\"></div>\n"},
	{"11", "$\n", "<p>$</p>\n"},
	{"10", "lu$$a^2 + b^2 = \\color{red}c^2$$te\n", "<p>lu\n<div class=\"language-math\">a^2 + b^2 = \\color{red}c^2</div>\nte</p>\n"},
	{"9", "b$\\color{red}a^2$a\n", "<p>b<span class=\"language-math\">\\color{red}a^2</span>a</p>\n"},
	{"8", "lu$a^2 + b^2 = \\color{red}c^2$1te\n", "<p>lu$a^2 + b^2 = \\color{red}c^2$1te</p>\n"},
	{"7", "lu$1a^2 + b^2 = \\color{red}c^2$te\n", "<p>lu$1a^2 + b^2 = \\color{red}c^2$te</p>\n"},
	{"6", "lu$a^2 + b^2 = \\color{red}c^2$te$a^2$m\n", "<p>lu<span class=\"language-math\">a^2 + b^2 = \\color{red}c^2</span>te<span class=\"language-math\">a^2</span>m</p>\n"},
	{"5", "lu$a^2 + b^2 = \\color{red}c^2$te\n", "<p>lu<span class=\"language-math\">a^2 + b^2 = \\color{red}c^2</span>te</p>\n"},
	{"4", "lu$$a^2 + b^2 = \\color{red}c^2$$te\n", "<p>lu\n<div class=\"language-math\">a^2 + b^2 = \\color{red}c^2</div>\nte</p>\n"},
	{"3", "$$\na^2 + b^2 = \\color{red}c^2\n$$\n", "<div class=\"language-math\">a^2 + b^2 = \\color{red}c^2</div>\n"},
	{"2", "| $a^2 + b^2 = \\color{red}c^2$ | bar |\n| --- | --- |\n| baz | bim |\n", "<table>\n<thead>\n<tr>\n<th><span class=\"language-math\">a^2 + b^2 = \\color{red}c^2</span></th>\n<th>bar</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>baz</td>\n<td>bim</td>\n</tr>\n</tbody>\n</table>\n"},
	{"1", "$a^2 + b^2 = \\color{red}c^2$\n", "<p><span class=\"language-math\">a^2 + b^2 = \\color{red}c^2</span></p>\n"},
	{"0", "$$a^2 + b^2 = \\color{red}c^2$$\n", "<div class=\"language-math\">a^2 + b^2 = \\color{red}c^2</div>\n"},
}

func TestVditorMathBlockBoundary(t *testing.T) {
	engine := lute.New()
	for mode, convert := range map[string]func(string) string{
		"IR":      func(md string) string { return engine.VditorIRDOM2Md(engine.Md2VditorIRDOM(md)) },
		"WYSIWYG": func(md string) string { return engine.VditorDOM2Md(engine.Md2VditorDOM(md)) },
	} {
		for _, tc := range []struct{ input, want string }{
			{"text: $$a=b$$", "text:\n\n$$\na=b\n$$\n"},
			{"text: $$a=b$$ end", "text:\n\n$$\na=b\n$$\n\nend\n"},
			{"text: $$a=b$$    code", "text:\n\n$$\na=b\n$$\n\n```\ncode\n```\n"},
			{"> - text: $$a=b$$", "> - text:\n>   $$\n>   a=b\n>   $$\n"},
			{"text:  $$a  b$$", "text:\n\n$$\na  b\n$$\n"},
			{"text: $a=b$", "text: $a=b$\n"},
			{"```\ntext: $$a=b$$  \n```", "```\ntext: $$a=b$$  \n```\n"},
		} {
			if got := convert(tc.input); got != tc.want {
				t.Errorf("%s: %q became %q, want %q", mode, tc.input, got, tc.want)
			}
			if got := convert(tc.want); got != tc.want {
				t.Errorf("%s: second pass changed %q to %q", mode, tc.want, got)
			}
		}
	}
}

func TestMath(t *testing.T) {
	luteEngine := lute.New()
	luteEngine.SetHeadingID(true)
	for _, test := range mathTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}

var inlineMathTests = []parseTest{
	{"1", "$123$", "<p>$123$</p>\n"},
	{"0", "$foo$", "<p><span class=\"language-math\">foo</span></p>\n"},
}

func TestInlineMath(t *testing.T) {
	luteEngine := lute.New()
	luteEngine.SetInlineMath(true)

	for _, test := range inlineMathTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}

var inlineMathDisabledTests = []parseTest{
	{"0", "$foo$", "<p>$foo$</p>\n"},
}

func TestInlineMathDisabled(t *testing.T) {
	luteEngine := lute.New()
	luteEngine.SetInlineMath(false)

	for _, test := range inlineMathDisabledTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}

var inlineMathDigitAllowTests = []parseTest{

	{"1", "$1$2", "<p><span class=\"language-math\">1</span>2</p>\n"},
	{"0", "$1$", "<p><span class=\"language-math\">1</span></p>\n"},
}

func TestInlineMathDigit(t *testing.T) {
	luteEngine := lute.New()
	luteEngine.SetInlineMathAllowDigitAfterOpenMarker(true)

	for _, test := range inlineMathDigitAllowTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}
