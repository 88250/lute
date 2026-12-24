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

var yamlFrontMatterTests = []parseTest{

	{"0", "---\ntitle: Hello World\n---\n", "<pre class=\"vditor-yml-front-matter\"><code class=\"language-yaml\">title: Hello World</code></pre>\n"},
}

func TestYamlFrontMatter(t *testing.T) {
	luteEngine := lute.New() // 默认已经开启 YAML Front Matter 支持

	for _, test := range yamlFrontMatterTests {
		html := luteEngine.MarkdownStr(test.name, test.from)
		if test.to != html {
			t.Fatalf("test case [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, test.to, html, test.from)
		}
	}
}

var yamlFrontMatterRoundTripTests = []parseTest{

	{"0", "---\ntitle: a\n---\n\ntext\n", "---\ntitle: a\n---\n\ntext\n"},
	{"1", "---\ntitle: a\n---\n\n# heading\n", "---\ntitle: a\n---\n\n# heading\n"},
	{"2", "---\ntitle: a\n---\n\n* item\n", "---\ntitle: a\n---\n\n* item\n"},
	{"3", "---\ntitle: a\n---\n", "---\ntitle: a\n---\n"},
	{"4", "---\ntitle: a\n---\ntext\n", "---\ntitle: a\n---\n\ntext\n"},
}

func TestYamlFrontMatterRoundTrip(t *testing.T) {
	luteEngine := lute.New()

	for _, test := range yamlFrontMatterRoundTripTests {
		for mode, markdown := range map[string]string{
			"format":  luteEngine.FormatStr(test.name, test.from),
			"ir":      luteEngine.VditorIRDOM2Md(luteEngine.Md2VditorIRDOM(test.from)),
			"wysiwyg": luteEngine.VditorDOM2Md(luteEngine.Md2VditorDOM(test.from)),
			"again":   luteEngine.FormatStr(test.name, test.to),
		} {
			if test.to != markdown {
				t.Errorf("test case [%s] in mode [%s] failed\nexpected\n\t%q\ngot\n\t%q\noriginal markdown text\n\t%q", test.name, mode, test.to, markdown, test.from)
			}
		}
	}
}
