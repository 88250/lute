package test

import (
	"strings"
	"testing"

	"github.com/88250/lute"
)

func TestProtyleHighlightSpaceAcrossFormatting(t *testing.T) {
	engine := lute.New()
	engine.SetTextMark(true)
	engine.SetKramdownIAL(true)
	engine.SetProtyleWYSIWYG(true)
	engine.SetMark(true)

	for _, content := range []string{
		`<span data-type="mark">C) </span><span data-type="strong mark">为例（</span>若`,
		`<span data-type="mark">C)</span><span data-type="strong mark"> 为例（</span>若`,
	} {
		dom := `<div data-node-id="20261130000000-abcdefg" data-type="NodeParagraph"><div contenteditable="true">` + content + `</div></div>`
		tree := engine.BlockDOM2Tree(dom)
		for name, rendered := range map[string]string{
			"save": engine.Tree2BlockDOM(tree, engine.RenderOptions, engine.ParseOptions),
			"spin": engine.SpinBlockDOM(dom),
		} {
			if !strings.Contains(rendered, content) {
				t.Errorf("%s did not preserve the mark boundary: %s", name, rendered)
			}
		}
	}
}
