package lute

import (
	"slices"
	"strings"

	"github.com/88250/lute/html"
	"github.com/88250/lute/html/atom"
	"github.com/88250/lute/parse"
)

type latexMathDOMText struct {
	node       *html.Node
	start, end int
}

// Normalize only visible text runs, before HTML marker escaping. Formatting around a formula
// survives, and a formula split across inline formatting nodes is still recognized once.
func normalizeLatexMathDOM(root *html.Node, inline bool) {
	if root == nil || skipLatexMathDOM(root) {
		return
	}
	var refs []latexMathDOMText
	var text strings.Builder
	var blocks []*html.Node
	display := root.DataAtom == atom.Body || root.DataAtom == atom.P || root.DataAtom == atom.Div ||
		root.DataAtom == atom.Section || root.DataAtom == atom.Li || root.DataAtom == atom.Blockquote ||
		root.DataAtom == atom.Td || root.DataAtom == atom.Th
	flush := func() {
		if len(refs) > 0 {
			blocks = append(blocks, replaceLatexMathDOMRun(refs, text.String(), inline, display)...)
		}
		refs = nil
		text.Reset()
	}
	var collect func(*html.Node)
	collect = func(n *html.Node) {
		if n.Type == html.TextNode || n.DataAtom == atom.Br {
			value := n.Data
			if n.DataAtom == atom.Br {
				value = "\n"
			}
			start := text.Len()
			text.WriteString(value)
			refs = append(refs, latexMathDOMText{n, start, text.Len()})
			return
		}
		if skipLatexMathDOM(n) {
			flush()
			// 网页划选的 KaTeX 带有独立的显示类型，不能让段落中的其他文字将其降为行级公式。
			if display && n.DataAtom == atom.Span && domAttr(n, "data-type") == "" && strings.Contains(domAttr(n, "class"), "katex") {
				if tex, block := kaTeXFormula(n); tex != "" {
					if latexMathDisplay(n, block) {
						math := latexMathBlockDOM(tex)
						n.InsertBefore(math)
						blocks = append(blocks, math)
						n.Unlink()
					} else if block {
						n.InsertBefore(latexMathInlineDOM(tex))
						n.Unlink()
					}
				}
			}
			return
		}
		if isLatexMathInlineDOM(n) {
			for child := n.FirstChild; child != nil; {
				next := child.NextSibling
				collect(child)
				child = next
			}
			return
		}
		flush()
		normalizeLatexMathDOM(n, inline)
	}
	for child := root.FirstChild; child != nil; {
		next := child.NextSibling
		collect(child)
		child = next
	}
	flush()
	for i := len(blocks) - 1; i >= 0; i-- {
		liftLatexMathBlock(blocks[i])
	}
	if len(blocks) > 0 && (root.DataAtom == atom.Td || root.DataAtom == atom.Th) {
		wrapLatexMathCellText(root)
	}
}

func skipLatexMathDOM(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Pre, atom.Code, atom.Kbd, atom.Script, atom.Style, atom.Textarea, atom.Math, atom.Svg, atom.A:
		return true
	}
	typ := strings.Fields(strings.ToLower(domAttr(n, "data-type")))
	for _, field := range typ {
		if field == "inline-math" || field == "nodemathblock" || field == "code" {
			return true
		}
	}
	class := strings.ToLower(domAttr(n, "class"))
	return strings.Contains(class, "katex") || strings.Contains(class, "mathjax") || domAttr(n, "data-tex") != ""
}

func domAttr(n *html.Node, name string) string {
	for _, attr := range n.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func isLatexMathInlineDOM(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Span, atom.Strong, atom.B, atom.Em, atom.I, atom.U, atom.S, atom.Del, atom.Sub, atom.Sup, atom.Font, atom.Small, atom.Mark:
		return true
	}
	return false
}

func latexMathDisplay(n *html.Node, fallback bool) bool {
	for ; n != nil; n = n.Parent {
		switch domAttr(n, "data-math-display") {
		case "true":
			return true
		case "false":
			return false
		}
		if !isLatexMathInlineDOM(n) && n.Type != html.TextNode {
			break
		}
	}
	return fallback
}

func latexMathInlineDOM(tex string) *html.Node {
	math := &html.Node{Type: html.ElementNode, DataAtom: atom.Span, Data: "span", Attr: []*html.Attribute{
		{Key: "data-type", Val: "inline-math"}, {Key: "data-content", Val: tex},
	}}
	// 保留公式文本，避免外层段落及单元格富文本转换将嵌套行内包装误判为空内容。
	math.AppendChild(&html.Node{Type: html.TextNode, Data: tex})
	return math
}

func latexMathBlockDOM(tex string) *html.Node {
	math := &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div", Attr: []*html.Attribute{{Key: "class", Val: "language-math"}}}
	math.AppendChild(&html.Node{Type: html.TextNode, Data: strings.TrimSpace(tex)})
	return math
}

// 逐层拆分公式两侧的样式和段落，保持原有顺序，不能把块级公式嵌套在行级节点中。
func liftLatexMathBlock(math *html.Node) {
	for parent := math.Parent; parent != nil && parent.Parent != nil; parent = math.Parent {
		span := isLatexMathInlineDOM(parent)
		if !span && parent.DataAtom != atom.P && parent.DataAtom != atom.Div && parent.DataAtom != atom.Section {
			break
		}
		for _, n := range []*html.Node{math.PrevSibling, math.NextSibling} {
			if n == nil {
				continue
			}
			if n.Type == html.TextNode {
				if n == math.PrevSibling {
					n.Data = strings.TrimRight(n.Data, " \t\r\n")
				} else {
					n.Data = strings.TrimLeft(n.Data, " \t\r\n")
				}
			}
			if n.DataAtom == atom.Br || n.Type == html.TextNode && n.Data == "" {
				n.Unlink()
			}
		}
		if math.NextSibling != nil {
			tail := &html.Node{Type: parent.Type, Data: parent.Data, DataAtom: parent.DataAtom}
			for _, attr := range parent.Attr {
				if attr.Key != "id" {
					cloned := *attr
					tail.Attr = append(tail.Attr, &cloned)
				}
			}
			for math.NextSibling != nil {
				child := math.NextSibling
				child.Unlink()
				tail.AppendChild(child)
			}
			parent.InsertAfter(tail)
		}
		parent.InsertAfter(math)
		if parent.FirstChild == nil {
			parent.Unlink()
		}
		if !span {
			return
		}
	}
}

// 单元格直接以文本开头时不会启用富文本解析，给块级公式两侧的行级内容补齐段落。
func wrapLatexMathCellText(parent *html.Node) {
	var p *html.Node
	for n := parent.FirstChild; n != nil; {
		next := n.NextSibling
		if n.Type == html.TextNode || isLatexMathInlineDOM(n) || n.DataAtom == atom.Code || n.DataAtom == atom.A || n.DataAtom == atom.Br {
			if p == nil {
				p = &html.Node{Type: html.ElementNode, Data: "p", DataAtom: atom.P}
				n.InsertBefore(p)
			}
			n.Unlink()
			p.AppendChild(n)
		} else {
			p = nil
		}
		n = next
	}
}

func replaceLatexMathDOMRun(refs []latexMathDOMText, text string, inline, display bool) (blocks []*html.Node) {
	type match struct {
		start, end, first int
		content           string
		block             bool
	}
	var matches []match
	first := 0
	tokens := []byte(text)
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i] == '$' {
			marker := "$"
			if tokens[i+1] == '$' {
				marker = "$$"
			}
			for j := i + len(marker); j < len(tokens); j++ {
				if tokens[j] == '\\' {
					j++
					continue
				}
				if strings.HasPrefix(text[j:], marker) {
					i = j + len(marker) - 1
					break
				}
			}
			continue
		}
		if tokens[i] != '\\' {
			continue
		}
		if tokens[i+1] == '\\' {
			i++
			continue
		}
		block := tokens[i+1] == '['
		if !block && tokens[i+1] != '(' {
			continue
		}
		content, consumed := parse.MatchLatexMath(tokens[i:], block)
		if consumed == 0 {
			continue
		}
		for refs[first].end <= i {
			first++
		}
		block = latexMathDisplay(refs[first].node, block)
		if block && !display || !block && !inline {
			continue
		}
		matches = append(matches, match{i, i + consumed, first, string(content), block})
		i += consumed - 1
	}
	for i := len(matches) - 1; i >= 0; i-- {
		m := matches[i]
		var math *html.Node
		if m.block {
			math = latexMathBlockDOM(m.content)
			blocks = append(blocks, math)
		} else {
			math = latexMathInlineDOM(m.content)
		}
		inserted := false
		for _, ref := range refs[m.first:] {
			if ref.start >= m.end {
				break
			}
			n := ref.node
			if n.DataAtom == atom.Br {
				n.Parent.RemoveChild(n)
				continue
			}
			start, end := max(0, m.start-ref.start), min(len(n.Data), m.end-ref.start)
			prefix, suffix := n.Data[:start], n.Data[end:]
			n.Data = prefix
			if !inserted {
				n.InsertAfter(math)
				inserted = true
			}
			if suffix != "" {
				if ref.end >= m.end {
					if ref.start <= m.start {
						math.InsertAfter(&html.Node{Type: html.TextNode, Data: suffix})
					} else {
						n.Data = suffix
					}
				}
			}
		}
	}
	slices.Reverse(blocks)
	return
}
