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
)

func TestVditorIRIndentedCodeRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		md   string
	}{
		{"top-level", "a\n\n    b\n      c\n\nd\n"},
		{"list-siblings", "- a\n\n      b\n\n- c\n"},
		{"blockquote", "> before\n>\n>     first\n>       second\n>\n> after\n"},
		{"literal-backticks", "    ````\n    alpha\n    ```\n\nafter\n"},
		{"literal-html-entities", "    <b>&\"\n    &lt;\n    &#96;&#96;&#96;\n"},
		{"existing-fence", "before\n\n~~~~text\n~~~\n  a\n~~~~\n\nafter\n"},
	}
	normal := lute.New()
	normal.RenderOptions.CodeSyntaxHighlight = false
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := normal.MarkdownStr("", tc.md)
			if !strings.Contains(want, "<pre>") {
				t.Fatalf("fixture has no code block: %q", want)
			}
			for _, preview := range []bool{true, false} {
				ir := lute.New()
				ir.SetVditorIR(true)
				ir.SetVditorCodeBlockPreview(preview)
				md := ir.VditorIRDOM2Md(ir.Md2VditorIRDOM(tc.md))
				if got := normal.MarkdownStr("", md); got != want {
					t.Errorf("preview=%t: round-trip Markdown %q\nwant HTML: %q\n got HTML: %q", preview, md, want, got)
				}
			}
		})
	}
}
