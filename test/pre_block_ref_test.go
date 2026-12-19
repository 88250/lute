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
)

func TestPreBlockRefRoundTrip(t *testing.T) {
	l := lute.New()
	l.SetTextMark(true)
	l.SetProtyleWYSIWYG(true)
	l.SetBlockRef(true)
	l.SetKramdownIAL(true)
	l.SetSanitize(true)
	const box = "20260101000000-abcdefg"
	for _, tt := range []struct{ types, kind, target, escaped string }{
		{"pre-block-ref", "", "a & b \"test\" <x>", "a &amp; b &quot;test&quot; &lt;x&gt;"},
		{"strong pre-block-ref", "dailyNote", "2026-12-20", "2026-12-20"},
	} {
		span := `<span data-type="` + tt.types + `" data-notebook="` + box + `" data-kind="` + tt.kind + `" data-target="` + tt.escaped + `" data-subtype="s">anchor</span>`
		dom := `<div data-type="NodeParagraph" data-node-id="20260101000000-1234567" class="p"><div contenteditable="true">` + span + span + `</div><div class="protyle-attr" contenteditable="false"></div></div>`
		for _, html := range []string{dom, l.SpinBlockDOM(dom), l.Md2BlockDOM(l.BlockDOM2Md(dom), false)} {
			tree := l.BlockDOM2Tree(html)
			count := 0
			ast.Walk(tree.Root, func(n *ast.Node, entering bool) ast.WalkStatus {
				if entering && n.IsTextMarkType("pre-block-ref") {
					count++
					if n.TextMarkPreBlockRefBox != box || n.TextMarkPreBlockRefKind != tt.kind || n.TextMarkPreBlockRefTarget != tt.target || n.TextMarkBlockRefSubtype != "s" || n.TextMarkTextContent != "anchor" || n.TextMarkBlockRefID != "" || n.IsTextMarkType("block-ref") || n.IsTextMarkType("strong") != (tt.kind != "") {
						t.Errorf("bad mark %q %q %q in %s", n.TextMarkPreBlockRefBox, n.TextMarkPreBlockRefTarget, n.TextMarkTextContent, html)
					}
				}
				return ast.WalkContinue
			})
			if count != 2 {
				t.Errorf("got %d marks in %s", count, html)
			}
		}
		if md := l.BlockDOM2StdMd(dom); strings.Contains(md, box) || !strings.Contains(md, "anchor") {
			t.Errorf("export %s", md)
		}
	}
}
