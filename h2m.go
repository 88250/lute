// Lute - 一款结构化的 Markdown 引擎，支持 Go 和 JavaScript
// Copyright (c) 2019-present, b3log.org
//
// Lute is licensed under Mulan PSL v2.
// You can use this software according to the terms and conditions of the Mulan PSL v2.
// You may obtain a copy of Mulan PSL v2 at:
//         http://license.coscl.org.cn/MulanPSL2
// THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND, EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT, MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
// See the Mulan PSL v2 for more details.

package lute

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	strconv "strconv"
	"strings"
	"unicode"

	"github.com/88250/lute/ast"
	"github.com/88250/lute/editor"
	"github.com/88250/lute/html"
	"github.com/88250/lute/html/atom"
	"github.com/88250/lute/lex"
	"github.com/88250/lute/parse"
	"github.com/88250/lute/render"
	"github.com/88250/lute/util"
)

// HTML2Markdown 将 HTML 转换为 Markdown。
func (lute *Lute) HTML2Markdown(htmlStr string) (markdown string, err error) {
	//fmt.Println(htmlStr)
	// 将字符串解析为 DOM 树
	tree := lute.HTML2Tree(htmlStr)

	// 将 AST 进行 Markdown 格式化渲染
	var formatted []byte
	renderer := render.NewFormatRenderer(tree, lute.RenderOptions, lute.ParseOptions)
	for nodeType, rendererFunc := range lute.HTML2MdRendererFuncs {
		renderer.ExtRendererFuncs[nodeType] = rendererFunc
	}
	formatted = renderer.Render()
	markdown = util.BytesToStr(formatted)
	return
}

// HTML2Tree 将 HTML 转换为 AST。
func (lute *Lute) HTML2Tree(dom string) (ret *parse.Tree) {
	htmlRoot := util.ParseHTML(dom)
	return lute.HTMLNode2Tree(htmlRoot)
}

func (lute *Lute) HTMLNode2Tree(n *html.Node) (ret *parse.Tree) {
	if nil == n {
		return nil
	}
	if lute.ParseOptions.LatexMath {
		normalizeLatexMathDOM(n, lute.ParseOptions.InlineMath)
	}

	// 调整 DOM 结构
	if lute.ParseOptions.ProtyleWYSIWYG && !lute.ParseOptions.DisableTableCellRich {
		preserveHTMLTableCellStructure(n)
	}
	lute.fixTableStructure(n)
	lute.adjustVditorDOM(n)

	// 将 HTML 树转换为 Markdown AST
	ret = &parse.Tree{Name: "", Root: &ast.Node{Type: ast.NodeDocument}, Context: &parse.Context{ParseOption: lute.ParseOptions}}
	ret.Context.Tip = ret.Root
	for c := n.FirstChild; nil != c; c = c.NextSibling {
		lute.genASTByDOM(c, ret)
	}

	// 调整树结构
	var previousLis, unlinks []*ast.Node
	ast.Walk(ret.Root, func(n *ast.Node, entering bool) ast.WalkStatus {
		if entering {
			if ast.NodeList == n.Type {
				// ul.ul => ul.li.ul
				if nil != n.Parent && ast.NodeList == n.Parent.Type {
					previousLi := n.Previous
					if nil != previousLi {
						previousLis = append(previousLis, previousLi)
						unlinks = append(unlinks, n)
					}
				}
			}
		}
		return ast.WalkContinue
	})
	for i, unlink := range unlinks {
		unlink.Unlink()
		previousLis[i].AppendChild(unlink)
	}
	styled := false
	ast.Walk(ret.Root, func(node *ast.Node, entering bool) ast.WalkStatus {
		if entering && (node.Type == ast.NodeTextMark || node.Type == ast.NodeCodeSpan) && node.IALAttr("style") != "" {
			styled = true
		}
		return ast.WalkContinue
	})
	if styled {
		parse.NestedInlines2FlattedSpansHybrid(ret, false)
		ast.Walk(ret.Root, func(node *ast.Node, entering bool) ast.WalkStatus {
			if entering && node.Type == ast.NodeTextMark {
				parse.ApplyHTMLTextStyle(node, node.IALAttr("style"))
			}
			return ast.WalkContinue
		})
	}
	// 代码内容包含反引号时确定标记符长度，需要在上面平铺格式之后处理，否则补的空格会混入正文
	ast.Walk(ret.Root, func(node *ast.Node, entering bool) ast.WalkStatus {
		if !entering || ast.NodeCodeSpanContent != node.Type || 0 != node.Parent.CodeMarkerLen || !bytes.Contains(node.Tokens, []byte("`")) {
			return ast.WalkContinue
		}
		node.Parent.CodeMarkerLen = 2
		for _, run := range bytes.FieldsFunc(node.Tokens, func(r rune) bool { return '`' != r }) {
			if 2 == len(run) {
				// 内容中存在连续两个反引号时不能使用两个反引号作为标记符，否则会提前结束代码
				node.Parent.CodeMarkerLen = 1
			}
		}
		if bytes.HasPrefix(node.Tokens, []byte("`")) || bytes.HasSuffix(node.Tokens, []byte("`")) {
			// 首尾需要同时补空格，解析时才会剔除
			node.Tokens = append(append([]byte(" "), node.Tokens...), ' ')
		}
		return ast.WalkContinue
	})
	return ret
}

// escapeHTMLTextMarkers 将 HTML 文本中的标记符保存为转义节点，避免格式扁平化时将转义符混入正文。
func escapeHTMLTextMarkers(node *ast.Node) {
	start := 0
	for i, token := range node.Tokens {
		if !lex.IsProtyleInlineMarker(token) {
			continue
		}
		if start < i {
			node.InsertBefore(&ast.Node{Type: node.Type, Tokens: node.Tokens[start:i]})
		}
		backslash := &ast.Node{Type: ast.NodeBackslash}
		backslash.AppendChild(&ast.Node{Type: ast.NodeBackslashContent, Tokens: node.Tokens[i : i+1]})
		node.InsertBefore(backslash)
		start = i + 1
	}
	if start == 0 {
		return
	}
	if start < len(node.Tokens) {
		node.Tokens = node.Tokens[start:]
	} else {
		node.Unlink()
	}
}

// fixTableStructure 直接修改传入的 *html.Node 树，完美兼容 th、td 以及 colspan、rowspan 合并单元格。
// 外部 HTML（如从浏览器、Excel、Word 复制）的合并单元格遵循 HTML 标准：被合并覆盖的位置没有对应的
// td/th 节点。而思源内部规范需要这些位置存在 class="fn__none" 的占位单元格（见 parse/table.go、
// spin_block_test.go 用例 112-116）。本函数按表格做二维网格计算，在跨行/跨列覆盖的位置补齐占位 td，
// 同时保留原“补齐残缺行列数”的行为。
func (lute *Lute) fixTableStructure(root *html.Node) {
	if root == nil {
		return
	}

	// 1. 递归查找 root 节点下的所有 table 节点，按表格分组处理以避免多表格相互污染列数
	var tableNodes []*html.Node
	var findTables func(*html.Node)
	findTables = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.Table {
			tableNodes = append(tableNodes, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findTables(c)
		}
	}
	findTables(root)

	for _, table := range tableNodes {
		lute.fixOneTableStructure(table)
	}
}

// fixOneTableStructure 处理单个 table：计算 maxCols 并补齐 fn__none 占位单元格。
func (lute *Lute) fixOneTableStructure(table *html.Node) {
	// 收集该 table 下的所有 tr（跨 thead/tbody/tfoot）
	var trNodes []*html.Node
	var findTRs func(*html.Node)
	findTRs = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.Tr {
			trNodes = append(trNodes, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findTRs(c)
		}
	}
	findTRs(table)
	if 0 == len(trNodes) {
		return
	}

	// 辅助函数：读取单元格的 colspan（默认 1，非法值视为 1）
	readColspan := func(cell *html.Node) int {
		if cs := util.DomAttrValue(cell, "colspan"); "" != cs {
			if val, err := strconv.Atoi(cs); err == nil && val > 0 {
				return val
			}
		}
		return 1
	}
	// 辅助函数：读取单元格的 rowspan（默认 1，非法值视为 1）
	readRowspan := func(cell *html.Node) int {
		if rs := util.DomAttrValue(cell, "rowspan"); "" != rs {
			if val, err := strconv.Atoi(rs); err == nil && val > 0 {
				return val
			}
		}
		return 1
	}

	// 2. 遍历所有 tr，先用 colspan 权重算出真实最大总列数（保留原逻辑）
	maxCols := 0
	for _, tr := range trNodes {
		rowCols := 0
		for c := tr.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && (c.DataAtom == atom.Td || c.DataAtom == atom.Th) {
				if "fn__none" == util.DomAttrValue(c, "class") {
					// 已有的占位单元格不计入逻辑列（它们是被覆盖的位置）
					continue
				}
				rowCols += readColspan(c)
			}
		}
		if rowCols > maxCols {
			maxCols = rowCols
		}
	}
	if 0 == maxCols {
		return
	}

	// 3. 二维网格：occupied[row][col] 标记被跨行/跨列单元格覆盖的位置
	// 用模拟 HTML 表格布局的方式补齐占位单元格
	// 第 3 步统一处理所有行（含表头）：colspan 单元格后补 fn__none 占位、被 rowspan 覆盖处补占位、行末补齐，
	// 使每行物理 td 数恰好等于 maxCols，从而 GFM 往返时各行 | 数一致，避免右侧列错位。
	rowCount := len(trNodes)
	occupied := make([][]bool, rowCount)
	for i := range occupied {
		occupied[i] = make([]bool, maxCols)
	}

	isCell := func(c *html.Node) bool {
		return c.Type == html.ElementNode && (c.DataAtom == atom.Td || c.DataAtom == atom.Th)
	}
	isPlaceholder := func(c *html.Node) bool {
		return isCell(c) && "fn__none" == util.DomAttrValue(c, "class")
	}

	for ri, tr := range trNodes {
		colIdx := 0
		// 预先收集本行的真实单元格（跳过已有的占位 td，它们属于被覆盖位置）
		var realCells []*html.Node
		for c := tr.FirstChild; c != nil; c = c.NextSibling {
			if isCell(c) && !isPlaceholder(c) {
				realCells = append(realCells, c)
			}
		}

		for _, cell := range realCells {
			// 跳过被占用列（被上方 rowspan 覆盖的位置）：在 cell 之前插入 fn__none 占位 td
			for colIdx < maxCols && occupied[ri][colIdx] {
				insertPlaceholderBefore(cell)
				colIdx++
			}
			if colIdx >= maxCols {
				// 超出表格宽度的单元格，忽略（理论上不应发生，maxCols 已按 colspan 算过）
				break
			}

			colspan := readColspan(cell)
			// 读取 rowspan 并截断到表格剩余行数，避免越界
			rowspan := readRowspan(cell)
			if remaining := rowCount - ri; rowspan > remaining {
				rowspan = remaining
			}

			// 标记二维占用（包含起始格自身）
			for dr := 0; dr < rowspan && ri+dr < rowCount; dr++ {
				for dc := 0; dc < colspan && colIdx+dc < maxCols; dc++ {
					occupied[ri+dr][colIdx+dc] = true
				}
			}
			// 单元格跨多列时，在其后补 (colspan-1) 个 fn__none 占位 td，使本行物理 td 数与逻辑列数一致。
			// 否则 GFM 表格按 | 数对齐时该行会少列，导致 markdown 往返后右侧内容串列。
			//（与思源内部规范一致：colspan 单元格后跟 fn__none 占位，见 spin_block_test 用例 112/113）
			for dc := 1; dc < colspan && colIdx+dc <= maxCols; dc++ {
				appendPlaceholderAfter(cell)
			}
			colIdx += colspan
		}

		// 行末：补齐到 maxCols
		for colIdx < maxCols {
			if occupied[ri][colIdx] {
				// 被 rowspan 覆盖的位置：插 fn__none 占位 td
				appendPlaceholder(tr, true)
			} else {
				// 行本身列数不足（残缺表格）：补普通空 td，不加 fn__none
				appendPlaceholder(tr, false)
			}
			colIdx++
		}
	}

	// 4. 处理 thead：如果表格没有 <thead>，且首行含 rowspan>1 的单元格，
	// 则用 <thead> 包裹首行 rowspan 覆盖的所有行，避免 rowspan 跨越 thead/tbody 边界导致渲染错乱
	//（siyuan 内部规范要求 rowspan 覆盖的行与起始格在同一 section）
	if 1 > len(util.DomChildrenByType(table, atom.Thead)) && 0 < len(trNodes) {
		firstTR := trNodes[0]
		theadRows := 1
		for c := firstTR.FirstChild; nil != c; c = c.NextSibling {
			if html.ElementNode != c.Type || (atom.Th != c.DataAtom && atom.Td != c.DataAtom) {
				continue
			}
			if rs := util.DomAttrValue(c, "rowspan"); "" != rs {
				if val, err := strconv.Atoi(rs); err == nil && val > theadRows {
					theadRows = val
				}
			}
		}
		if theadRows > 1 && theadRows <= len(trNodes) {
			// 用 <thead> 包裹前 theadRows 个 tr
			thead := &html.Node{Type: html.ElementNode, DataAtom: atom.Thead, Data: atom.Thead.String()}
			// 在第一个 tr 之前插入 thead（无论它在 tbody 里还是 table 直接子节点）
			firstTR.InsertBefore(thead)
			for i := 0; i < theadRows; i++ {
				tr := trNodes[i]
				tr.Parent.RemoveChild(tr)
				thead.AppendChild(tr)
			}
		}
	}
}

// insertPlaceholderBefore 在 ref 之前插入一个 class="fn__none" 的空 td。
func insertPlaceholderBefore(ref *html.Node) {
	td := newPlaceholderTD()
	ref.InsertBefore(td)
}

// appendPlaceholder 将一个空 td 追加到 tr 末尾。fnNone 为 true 时标记为 class="fn__none"（合并覆盖占位）。
func appendPlaceholder(tr *html.Node, fnNone bool) {
	tr.AppendChild(newTD(fnNone))
}

// appendPlaceholderAfter 在 ref 之后插入一个 class="fn__none" 的空 td，用作 colspan 单元格横向覆盖的占位。
func appendPlaceholderAfter(ref *html.Node) {
	td := newPlaceholderTD()
	ref.InsertAfter(td)
}

// newPlaceholderTD 构造一个 <td class="fn__none"></td> 节点（合并单元格覆盖占位）。
func newPlaceholderTD() *html.Node {
	return newTD(true)
}

// newTD 构造一个空 <td> 节点。fnNone 为 true 时添加 class="fn__none"。
func newTD(fnNone bool) *html.Node {
	td := &html.Node{
		Type:     html.ElementNode,
		DataAtom: atom.Td,
		Data:     atom.Td.String(),
	}
	if fnNone {
		td.Attr = []*html.Attribute{{Key: "class", Val: "fn__none"}}
	}
	return td
}

// extractTableCaption 将外部 HTML 表格标题规范化为思源表格 caption IAL，并从表格 DOM 中移除原节点。
func extractTableCaption(table *html.Node) string {
	for caption := table.FirstChild; nil != caption; caption = caption.NextSibling {
		if atom.Caption != caption.DataAtom {
			continue
		}

		title := strings.TrimSpace(util.DomText(caption))
		style := util.DomAttrValue(caption, "style")
		caption.Unlink()
		if "" == title {
			return ""
		}

		captionHTML := `<caption contenteditable="false"`
		if tableCaptionAtBottom(style) {
			captionHTML += ` style="caption-side: bottom;"`
		}
		captionHTML += ">" + html.EscapeHTMLStr(title) + "</caption>"
		return html.EscapeHTMLStr(captionHTML)
	}
	return ""
}

// tableCaptionAtBottom 判断外部表格标题是否明确设置在表格下方。
func tableCaptionAtBottom(style string) bool {
	for _, declaration := range strings.Split(style, ";") {
		parts := strings.SplitN(declaration, ":", 2)
		if 2 != len(parts) || !strings.EqualFold(strings.TrimSpace(parts[0]), "caption-side") {
			continue
		}
		value := strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(parts[1])), "!important"))
		return "bottom" == value
	}
	return false
}

// setTableCellSpanIAL 保留表格合并结构和与表头不同的水平对齐样式，忽略外部网页的其它样式。
// class 仅保留由 fixTableStructure 插入的 fn__none 占位标记。
func setTableCellSpanIAL(node *ast.Node, n *html.Node) {
	if nil == node || nil == n {
		return
	}
	if atom.Th != n.DataAtom && atom.Td != n.DataAtom {
		return
	}

	colspan := util.DomAttrValue(n, "colspan")
	if "" != colspan {
		node.SetIALAttr("colspan", colspan)
	}
	rowspan := util.DomAttrValue(n, "rowspan")
	if "" != rowspan {
		node.SetIALAttr("rowspan", rowspan)
	}
	class := util.DomAttrValue(n, "class")
	if "fn__none" == class {
		// 仅保留思源合并单元格占位标记，丢弃外部网页的样式 class
		node.SetIALAttr("class", class)
	}
	if node.TableCellAlign != tableHeadCellAlign(node) {
		align := "start"
		switch node.TableCellAlign {
		case 1:
			align = "left"
		case 2:
			align = "center"
		case 3:
			align = "right"
		}
		node.SetIALAttr("style", "text-align: "+align+";")
	}
	if "" == colspan && "" == rowspan && "" == node.IALAttr("class") && "" == node.IALAttr("style") {
		return
	}

	ialTokens := parse.IAL2Tokens(node.KramdownIAL)
	ial := &ast.Node{Type: ast.NodeKramdownSpanIAL, Tokens: ialTokens}
	node.PrependChild(ial)
}

// tableHeadCellAlign 返回同一视觉列的表头对齐方式，供逐格样式往返使用。
func tableHeadCellAlign(node *ast.Node) int {
	if nil == node.Parent {
		return 0
	}
	column := 0
	for previous := node.Previous; nil != previous; previous = previous.Previous {
		if ast.NodeTableCell == previous.Type {
			column++
		}
	}
	table := node.Parent.Parent
	if nil != table && ast.NodeTableHead == table.Type {
		table = table.Parent
	}
	if nil == table || nil == table.FirstChild || ast.NodeTableHead != table.FirstChild.Type || nil == table.FirstChild.FirstChild {
		return 0
	}
	for cell := table.FirstChild.FirstChild.FirstChild; nil != cell; cell = cell.Next {
		if ast.NodeTableCell != cell.Type {
			continue
		}
		if 0 == column {
			return cell.TableCellAlign
		}
		column--
	}
	return 0
}

// trimTableCellTextTokens 清理表格单元格文本边界，并保留相邻行级节点之间的一个空格。
func trimTableCellTextTokens(n *html.Node, tokens []byte) []byte {
	trimmed := bytes.TrimSpace(tokens)
	if nil == n.Parent || (atom.Td != n.Parent.DataAtom && atom.Th != n.Parent.DataAtom) {
		return trimmed
	}
	if 0 == len(trimmed) {
		if nil != n.PrevSibling && nil != n.NextSibling &&
			(strings.ContainsRune(n.Data, ' ') || strings.ContainsRune(n.Data, '\u00a0')) {
			return []byte(" ")
		}
		return nil
	}
	runes := []rune(n.Data)
	if nil != n.PrevSibling && atom.Br != n.PrevSibling.DataAtom && 0 < len(runes) &&
		(' ' == runes[0] || '\u00a0' == runes[0]) {
		trimmed = append([]byte(" "), trimmed...)
	}
	if nil != n.NextSibling && atom.Br != n.NextSibling.DataAtom && 0 < len(runes) &&
		(' ' == runes[len(runes)-1] || '\u00a0' == runes[len(runes)-1]) {
		trimmed = append(trimmed, ' ')
	}
	return trimmed
}

// genASTByDOM 根据指定的 DOM 节点 n 进行深度优先遍历并逐步生成 Markdown 语法树 tree。
func (lute *Lute) genASTByDOM(n *html.Node, tree *parse.Tree) {
	normalizeCodeBlockBanner(n)
	normalizeNestedTextMarkDOM(n)
	if lute.genASTByTabsDOM(n, tree) {
		return
	}
	if html.CommentNode == n.Type || atom.Meta == n.DataAtom {
		return
	}

	if "svg" == n.Namespace {
		return
	}

	dataRender := util.DomAttrValue(n, "data-render")
	if "1" == dataRender {
		return
	}

	class := util.DomAttrValue(n, "class")
	if strings.HasPrefix(class, "line-number") &&
		!strings.HasPrefix(class, "line-numbers" /* 简书代码块 https://github.com/siyuan-note/siyuan/issues/4361 */) {
		return
	}

	if strings.Contains(class, "mw-editsection") {
		// 忽略 Wikipedia [编辑] Do not clip the `Edit` element next to Wikipedia headings https://github.com/siyuan-note/siyuan/issues/11600
		return
	}

	if strings.Contains(class, "citation-comment") {
		// 忽略 Wikipedia 引用中的注释 https://github.com/siyuan-note/siyuan/issues/11640
		return
	}

	if lute.genASTByCalloutDOM(n, tree) {
		return
	}

	if 0 == n.DataAtom && html.ElementNode == n.Type { // 自定义标签
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			lute.genASTByDOM(c, tree)
		}
		return
	}

	node := &ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(n.Data)}
	textStyle := ""
	if lute.ParseOptions.ProtyleWYSIWYG {
		textStyle = parse.HTMLNodeTextStyle(n).CSS()
		defer func() {
			if node.Parent == nil || textStyle == "" {
				return
			}
			if node.Type == ast.NodeCodeSpan {
				node.SetIALAttr("style", textStyle)
				node.InsertAfter(&ast.Node{Type: ast.NodeKramdownSpanIAL, Tokens: parse.IAL2Tokens(node.KramdownIAL)})
			} else {
				parse.ApplyHTMLTextStyle(node, textStyle)
				if node.Type == ast.NodeTextMark {
					parse.ApplyHTMLTextSemantics(node, n)
				}
			}
		}()
	}
	withIAL := false
	withDOMIAL := false
	if atom.Table == n.DataAtom {
		if caption := extractTableCaption(n); "" != caption {
			node.SetIALAttr("caption", caption)
			withIAL = true
		}
	}

	if 0 < len(lute.ParseOptions.HTML2MarkdownAttrs) {
		for _, attr := range n.Attr {
			if util.ContainsStr(attr.Key, lute.ParseOptions.HTML2MarkdownAttrs) {
				node.SetIALAttr(attr.Key, attr.Val)
				withIAL = true
				withDOMIAL = true
			}
			if strings.HasPrefix(attr.Key, "custom-") && util.ContainsStr("custom-*", lute.ParseOptions.HTML2MarkdownAttrs) {
				node.SetIALAttr(attr.Key, attr.Val)
				withIAL = true
				withDOMIAL = true
			}
		}
	}

	if withIAL {
		ialTokens := parse.IAL2Tokens(node.KramdownIAL)
		if withDOMIAL {
			ialTokens = lute.setBlockIAL2(n, node)
		}
		ial := &ast.Node{Type: ast.NodeKramdownBlockIAL, Tokens: ialTokens}
		defer tree.Context.TipAppendChild(ial)
	}

	switch n.DataAtom {
	case 0:
		class := util.DomAttrValue(n.PrevSibling, "class")
		if "fn__space5" == class {
			// 链滴剪藏图片时多了长宽显示 https://github.com/siyuan-note/siyuan/issues/10987
			return
		}

		if nil != n.Parent && atom.A == n.Parent.DataAtom {
			node.Type = ast.NodeLinkText
		}

		// 将 \n空格空格* 转换为\n
		for strings.Contains(string(node.Tokens), "\n  ") {
			node.Tokens = bytes.ReplaceAll(node.Tokens, []byte("\n  "), []byte("\n "))
		}
		node.Tokens = bytes.ReplaceAll(node.Tokens, []byte("\n "), []byte("\n"))
		node.Tokens = bytes.Trim(node.Tokens, "\t\n")

		if lute.parentIs(n, atom.Table) {
			if "\n" == n.Data {
				if nil == tree.Context.Tip.FirstChild || nil == n.NextSibling {
					break
				}

				tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeBr})
				break
			} else {
				if "" == strings.TrimSpace(n.Data) {
					node.Tokens = []byte(" ")
					tree.Context.Tip.AppendChild(node)
					break
				}
			}

			node.Tokens = trimTableCellTextTokens(n, node.Tokens)
			node.Tokens = bytes.ReplaceAll(node.Tokens, []byte("\n"), []byte(" "))
		}
		node.Tokens = bytes.ReplaceAll(node.Tokens, []byte{194, 160}, []byte{' '}) // 将 &nbsp; 转换为空格

		node.Tokens = bytes.ReplaceAll(node.Tokens, []byte("\n"), []byte{' '}) // 将 \n 转换为空格 https://github.com/siyuan-note/siyuan/issues/6052
		if ast.NodeStrong == tree.Context.Tip.Type ||
			ast.NodeEmphasis == tree.Context.Tip.Type ||
			ast.NodeStrikethrough == tree.Context.Tip.Type ||
			ast.NodeMark == tree.Context.Tip.Type ||
			ast.NodeSup == tree.Context.Tip.Type ||
			ast.NodeSub == tree.Context.Tip.Type {
			if bytes.HasPrefix(node.Tokens, []byte(" ")) || 1 > len(bytes.TrimSpace(node.Tokens)) {
				if nil != tree.Context.Tip.LastChild && tree.Context.Tip.LastChild.IsMarker() {
					node.Tokens = append([]byte(editor.Zwsp), node.Tokens...)
				}
			}
			if bytes.HasSuffix(node.Tokens, []byte(" ")) && nil == n.NextSibling {
				node.Tokens = append(node.Tokens, []byte(editor.Zwsp)...)
			}
		}

		if ast.NodeParagraph == tree.Context.Tip.Type && bytes.HasPrefix(node.Tokens, []byte("$$")) && bytes.HasSuffix(node.Tokens, []byte("$$")) && 2 == bytes.Count(node.Tokens, []byte("$$")) {
			// 将其转换为公式块 https://github.com/siyuan-note/siyuan/issues/14360
			tex := bytes.TrimSpace(node.Tokens[2 : len(node.Tokens)-2])
			appendMathBlock(tree, util.BytesToStr(tex))
			return
		}

		escapeMarkers := false
		if textStyle != "" || (nil != n.Parent && atom.Span == n.Parent.DataAtom && 0 == len(n.Parent.Attr)) {
			// 按原文解析，不处理转义
		} else {
			if lute.ParseOptions.ProtyleWYSIWYG {
				if ast.NodeLink != tree.Context.Tip.Type { // a 标签锚文本中的标记符不进行转义 https://github.com/siyuan-note/siyuan/issues/14733
					escapeMarkers = true
				}
			} else {
				node.Tokens = lex.EscapeCommonMarkers(node.Tokens)
				if lute.parentIs(n, atom.Table) {
					node.Tokens = bytes.ReplaceAll(node.Tokens, []byte("\\|"), []byte("|"))
					node.Tokens = bytes.ReplaceAll(node.Tokens, []byte("|"), []byte("\\|"))
				}
			}
		}

		if 1 > len(node.Tokens) {
			return
		}

		if ast.NodeListItem == tree.Context.Tip.Type || (nil != tree.Context.Tip.Parent && ast.NodeListItem == tree.Context.Tip.Parent.Type) ||
			(nil != tree.Context.Tip.Parent && nil != tree.Context.Tip.Parent.Parent && ast.NodeListItem == tree.Context.Tip.Parent.Parent.Type) {
			// 去掉文本中开头的列表项标记符 https://github.com/siyuan-note/siyuan/issues/14329
			if idx := bytes.Index(node.Tokens, []byte(". ")); 0 < idx {
				num := node.Tokens[:idx]
				isLi := true
				for _, b := range num {
					if !lex.IsDigit(b) {
						isLi = false
						break
					}
				}
				if isLi {
					node.Tokens = node.Tokens[idx+2:]
				}
			}
			if (nil != tree.Context.Tip.ListData && 0 == tree.Context.Tip.ListData.Typ) || (nil != tree.Context.Tip.Parent.ListData && 0 == tree.Context.Tip.Parent.ListData.Typ) ||
				(nil != tree.Context.Tip.Parent && nil != tree.Context.Tip.Parent.Parent.ListData && 0 == tree.Context.Tip.Parent.Parent.ListData.Typ) {
				if idx := bytes.Index(node.Tokens, []byte("•")); 0 == idx {
					node.Tokens = bytes.TrimSpace(bytes.TrimPrefix(node.Tokens, []byte("•")))
				}
				if idx := bytes.Index(node.Tokens, []byte("●")); 0 == idx {
					node.Tokens = bytes.TrimSpace(bytes.TrimPrefix(node.Tokens, []byte("●")))
				}
			}
		}

		if ast.NodeListItem == tree.Context.Tip.Type {
			p := &ast.Node{Type: ast.NodeParagraph}
			p.AppendChild(node)
			tree.Context.Tip.AppendChild(p)
			tree.Context.Tip = p
		} else {
			if nil != n.Parent && atom.Dt == n.Parent.DataAtom {
				strong := &ast.Node{Type: ast.NodeStrong}
				strong.AppendChild(&ast.Node{Type: ast.NodeStrongA6kOpenMarker, Tokens: util.StrToBytes("**")})
				strong.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				strong.AppendChild(&ast.Node{Type: ast.NodeStrongA6kCloseMarker, Tokens: util.StrToBytes("**")})
				tree.Context.Tip.AppendChild(strong)
				return
			}

			tree.Context.Tip.AppendChild(node)
		}
		if escapeMarkers {
			escapeHTMLTextMarkers(node)
		}
	case atom.P, atom.Div, atom.Section, atom.Dt, atom.Dd:
		if ast.NodeLink == tree.Context.Tip.Type {
			break
		}

		if lute.parentIs(n, atom.Table) {
			if nil != n.PrevSibling && strings.Contains(n.PrevSibling.Data, "\n") {
				break
			}

			if nil != n.NextSibling && strings.Contains(n.NextSibling.Data, "\n") {
				break
			}

			if nil == tree.Context.Tip.FirstChild {
				break
			}

			tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeBr})
			break
		}

		if ast.NodeHeading == tree.Context.Tip.Type {
			// h 下存在 div/p/section 则忽略分块
			break
		}

		class := util.DomAttrValue(n, "class")
		if atom.Div == n.DataAtom || atom.Section == n.DataAtom {
			if class == "language-math" && util.DomAttrValue(n, "data-math") == "" && n.FirstChild != nil && n.FirstChild.Type == html.TextNode && n.FirstChild.NextSibling == nil {
				appendMathBlock(tree, util.DomText(n))
				return
			}
			// 解析 GitHub 语法高亮代码块
			language := ""
			if strings.Contains(class, "-source-") {
				language = class[strings.LastIndex(class, "-source-")+len("-source-"):]
			} else if strings.Contains(class, "-text-html-basic") {
				language = "html"
			} else if strings.Contains(class, "language-") && !strings.Contains(class, "-math") {
				language = class[strings.LastIndex(class, "language-")+len("language-"):]
				if !render.NoHighlight(language) {
					language = ""
				}
			}
			if "" != language {
				node.Type = ast.NodeCodeBlock
				node.IsFencedCodeBlock = true
				node.AppendChild(&ast.Node{Type: ast.NodeCodeBlockFenceOpenMarker, Tokens: util.StrToBytes("```"), CodeBlockFenceLen: 3})
				node.AppendChild(&ast.Node{Type: ast.NodeCodeBlockFenceInfoMarker})
				buf := &bytes.Buffer{}
				node.LastChild.CodeBlockInfo = []byte(language)
				buf.WriteString(util.DomText(n))
				tokens := buf.Bytes()
				tokens = bytes.ReplaceAll(tokens, []byte("\u00A0"), []byte(" "))
				tokens = bytes.TrimSuffix(tokens, []byte("\n"+editor.Zwsp))
				content := &ast.Node{Type: ast.NodeCodeBlockCode, Tokens: tokens}
				node.AppendChild(content)
				node.AppendChild(&ast.Node{Type: ast.NodeCodeBlockFenceCloseMarker, Tokens: util.StrToBytes("```"), CodeBlockFenceLen: 3})
				tree.Context.Tip.AppendChild(node)
				return
			}

			// The browser extension supports CSDN formula https://github.com/siyuan-note/siyuan/issues/5624
			if strings.Contains(class, "MathJax") && nil != n.NextSibling && atom.Script == n.NextSibling.DataAtom && strings.Contains(util.DomAttrValue(n.NextSibling, "type"), "math/tex") {
				tex := util.DomText(n.NextSibling)
				appendMathBlock(tree, tex)
				n.NextSibling.Unlink()
				return
			}

			// The browser extension supports Wikipedia formula clipping https://github.com/siyuan-note/siyuan/issues/11583
			if tex := strings.TrimSpace(util.DomAttrValue(n, "data-tex")); "" != tex {
				appendMathBlock(tree, tex)
				return
			}
		}

		if strings.Contains(strings.ToLower(class), "mathjax") {
			return
		}

		if "" == strings.TrimSpace(util.DomText(n)) {
			for { // 这里用 for 是为了简化实现
				if util.DomExistChildByType(n, atom.Img, atom.Picture, atom.Annotation, atom.Iframe, atom.Video, atom.Audio, atom.Source, atom.Canvas, atom.Svg, atom.Math) {
					break
				}

				if tex := util.GetFormula(n); "" != tex {
					// https://github.com/siyuan-note/siyuan/issues/15457
					appendMathBlock(tree, tex)
					return
				}

				// span 可能是 TextMark 元素，也可能是公式，其他情况则忽略
				if slices.ContainsFunc(util.DomChildrenByType(n, atom.Span), func(span *html.Node) bool {
					return "" != util.DomAttrValue(span, "data-type") || "" != util.DomAttrValue(span, "data-tex")
				}) {
					break
				}
				return
			}
		}

		node.Type = ast.NodeParagraph
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		if ast.NodeLink == tree.Context.Tip.Type {
			break
		}

		node.Type = ast.NodeHeading
		node.HeadingLevel = int(node.Tokens[1] - byte('0'))
		node.AppendChild(&ast.Node{Type: ast.NodeHeadingC8hMarker, Tokens: util.StrToBytes(strings.Repeat("#", node.HeadingLevel))})
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Hr:
		node.Type = ast.NodeThematicBreak
		tree.Context.Tip.AppendChild(node)
	case atom.Blockquote:
		node.Type = ast.NodeBlockquote
		node.AppendChild(&ast.Node{Type: ast.NodeBlockquoteMarker, Tokens: util.StrToBytes(">")})
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Ol, atom.Ul:
		node.Type = ast.NodeList
		node.ListData = &ast.ListData{}
		if atom.Ol == n.DataAtom {
			node.ListData.Typ = 1
		}
		node.ListData.Tight = true
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Li:
		node.Type = ast.NodeListItem
		marker := util.DomAttrValue(n, "data-marker")
		var bullet byte
		if "" == marker {
			if nil != n.Parent && atom.Ol == n.Parent.DataAtom {
				start := util.DomAttrValue(n.Parent, "start")
				if "" == start {
					marker = "1."
				} else {
					marker = start + "."
				}

				if nil != tree.Context.Tip.LastChild && ast.NodeListItem == tree.Context.Tip.LastChild.Type && nil != tree.Context.Tip.LastChild.ListData {
					lastNum := tree.Context.Tip.LastChild.ListData.Marker[:len(tree.Context.Tip.LastChild.ListData.Marker)-1]
					lastNumInt := 0
					for _, b := range lastNum {
						lastNumInt = lastNumInt*10 + int(b-'0')
					}
					lastNumInt++
					marker = fmt.Sprintf("%d.", lastNumInt)
				}

			} else {
				marker = "*"
				bullet = marker[0]
			}
		} else {
			if nil != n.Parent && "1." != marker && atom.Ol == n.Parent.DataAtom && nil != n.Parent.Parent && (atom.Ol == n.Parent.Parent.DataAtom || atom.Ul == n.Parent.Parent.DataAtom) {
				// 子有序列表必须从 1 开始
				marker = "1."
			}
		}
		typ := 0
		if nil != tree.Context.Tip.ListData {
			typ = tree.Context.Tip.ListData.Typ
		}

		if 1 == typ && !strings.HasSuffix(marker, ".") {
			marker += "."
		}
		node.ListData = &ast.ListData{Typ: typ, Marker: []byte(marker), BulletChar: bullet}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Pre:
		normalizeCodeMirrorPre(n)
		firstc := n.FirstChild
		if nil == firstc {
			return
		}

		codes := util.DomChildrenByType(n, atom.Code)
		if 0 < len(codes) {
			// 删除第一个 code 之前的标签
			unlinks := []*html.Node{}
			for prev := codes[0].PrevSibling; nil != prev; prev = prev.PrevSibling {
				unlinks = append(unlinks, prev)
			}
			for _, unlink := range unlinks {
				unlink.Unlink()
			}
			firstc = n.FirstChild
			if nil == firstc {
				return
			}
		}

		class := util.DomAttrValue(firstc, "class")
		if strings.Contains(class, "iconfont") {
			// 处理 pre.i,ol 的情况，i 标签为“复制代码”或“隐藏代码”，ol 标签为“行号”
			// https://github.com/siyuan-note/siyuan/issues/15314
			firstc = firstc.NextSibling
			n.FirstChild.Unlink()
		}

		if atom.Em == firstc.DataAtom && nil != firstc.NextSibling && atom.Em == firstc.NextSibling.DataAtom {
			// pre.em,em,code 的情况，这两个 em 是“复制代码”和“隐藏代码” https://github.com/siyuan-note/siyuan/issues/13026

			if 0 < len(codes) {
				firstc = codes[0]
				if nil != firstc {
					unlinks := []*html.Node{}
					for prev := firstc.PrevSibling; nil != prev; prev = prev.PrevSibling {
						unlinks = append(unlinks, prev)
					}
					for _, unlink := range unlinks {
						unlink.Unlink()
					}
				}
			}
		}

		if atom.Div == firstc.DataAtom {
			if nil == firstc.NextSibling {
				if 1 == len(codes) {
					code := codes[0]
					// pre 下只有一个 div，且 div 下只有一个 code，那么将 pre.div 替换为 pre.code https://github.com/siyuan-note/siyuan/issues/11131
					code.Unlink()
					n.AppendChild(code)
					firstc.Unlink()
					firstc = n.FirstChild
				}
			} else {
				// pre 下全是 div，每个 div 为一行代码 https://github.com/siyuan-note/siyuan/issues/14195
				// 将其转换为 pre.code， code, ... code，每个 div 为一行代码，然后交由后续处理
				var unlinks, codes []*html.Node
				for div := firstc; nil != div; div = div.NextSibling {
					code := &html.Node{Data: "code", DataAtom: atom.Code, Type: html.ElementNode}
					for child := div.FirstChild; nil != child; child = div.FirstChild {
						child.Unlink()
						code.AppendChild(child)
					}
					codes = append(codes, code)
					unlinks = append(unlinks, div)
				}
				for _, unlink := range unlinks {
					unlink.Unlink()
				}
				for _, code := range codes {
					n.AppendChild(code)
				}
				firstc = n.FirstChild
			}
		}

		// 改进两种 pre.ol.li 的代码块解析 https://github.com/siyuan-note/siyuan/issues/11296
		// 第一种：将 pre.ol.li.p.span, span, ... span 转换为 pre.ol.li.p.code, code, ... code，然后交由第二种处理
		span2Code := false
		if atom.Ol == firstc.DataAtom && nil == firstc.NextSibling && nil != firstc.FirstChild && atom.Li == firstc.FirstChild.DataAtom &&
			nil != firstc.FirstChild.FirstChild && atom.P == firstc.FirstChild.FirstChild.DataAtom &&
			nil != firstc.FirstChild.FirstChild.FirstChild && (atom.Span == firstc.FirstChild.FirstChild.FirstChild.DataAtom || html.TextNode == firstc.FirstChild.FirstChild.FirstChild.Type) {
			for li := firstc.FirstChild; nil != li; li = li.NextSibling {
				code := &html.Node{Data: "code", DataAtom: atom.Code, Type: html.ElementNode}

				var spans []*html.Node
				if nil == li.FirstChild {
					continue
				}

				for span := li.FirstChild.FirstChild; nil != span; span = span.NextSibling {
					spans = append(spans, span)
				}

				for _, span := range spans {
					span.Unlink()
					code.AppendChild(span)
				}

				li.FirstChild.AppendChild(code)
				span2Code = true
			}
		}
		// 第二种：将 pre.ol.li.p.code, code, ... code 转换为 pre.code, code, ... code，然后交由后续处理
		if atom.Ol == firstc.DataAtom && nil == firstc.NextSibling && nil != firstc.FirstChild && atom.Li == firstc.FirstChild.DataAtom &&
			nil != firstc.FirstChild.FirstChild && atom.P == firstc.FirstChild.FirstChild.DataAtom &&
			nil != firstc.FirstChild.FirstChild.FirstChild && atom.Code == firstc.FirstChild.FirstChild.FirstChild.DataAtom {
			var lis, codes []*html.Node
			for li := firstc.FirstChild; nil != li; li = li.NextSibling {
				lis = append(lis, li)
				if nil == li.FirstChild {
					continue
				}
				codes = append(codes, li.FirstChild.FirstChild)
			}
			for _, li := range lis {
				li.Unlink()
			}
			for _, code := range codes {
				code.Unlink()
				n.AppendChild(code)
			}
			firstc.Unlink()
			firstc = n.FirstChild
		}

		if html.TextNode == firstc.Type || atom.Span == firstc.DataAtom || atom.Code == firstc.DataAtom || atom.Section == firstc.DataAtom || atom.Pre == firstc.DataAtom || atom.A == firstc.DataAtom || atom.Strong == firstc.DataAtom || atom.B == firstc.DataAtom || atom.I == firstc.DataAtom || atom.P == firstc.DataAtom {
			node.Type = ast.NodeCodeBlock
			node.IsFencedCodeBlock = true
			node.AppendChild(&ast.Node{Type: ast.NodeCodeBlockFenceOpenMarker, Tokens: util.StrToBytes("```"), CodeBlockFenceLen: 3})
			node.AppendChild(&ast.Node{Type: ast.NodeCodeBlockFenceInfoMarker})
			if atom.Code == firstc.DataAtom || atom.Span == firstc.DataAtom || atom.A == firstc.DataAtom {
				class := util.DomAttrValue(firstc, "class")
				if nil != n.Parent && nil != n.Parent.Parent {
					parentClass := util.DomAttrValue(n.Parent.Parent, "class")
					if strings.Contains(parentClass, "language-") {
						class = parentClass
					}
				}
				if strings.HasPrefix(class, "lang-") {
					class = strings.ReplaceAll(class, "lang-", "language-")
				}

				if !strings.Contains(class, "language-") {
					class = util.DomAttrValue(n, "class")
				}
				if strings.Contains(class, "language-") {
					language := class[strings.Index(class, "language-")+len("language-"):]
					language = strings.Split(language, " ")[0]
					if "fallback" != language && "chroma" != language {
						node.LastChild.CodeBlockInfo = []byte(language)
					}
				} else {
					if atom.Code == firstc.DataAtom && !span2Code {
						class := util.DomAttrValue(firstc, "class")
						if !strings.Contains(class, " ") {
							node.LastChild.CodeBlockInfo = []byte(class)
						}
					}
				}

				if 1 > len(node.LastChild.CodeBlockInfo) {
					class := util.DomAttrValue(n, "class")
					if !strings.Contains(class, " ") && "fallback" != class && "chroma" != class {
						node.LastChild.CodeBlockInfo = []byte(class)
					}
				}

				if 1 > len(node.LastChild.CodeBlockInfo) {
					lang := util.DomAttrValue(n, "data-language")
					if !strings.Contains(lang, " ") {
						node.LastChild.CodeBlockInfo = []byte(lang)
					}
				}

				if bytes.ContainsAny(node.LastChild.CodeBlockInfo, "-_ ") {
					node.LastChild.CodeBlockInfo = nil
				}
			}

			if atom.Code == firstc.DataAtom {
				if nil != firstc.NextSibling && atom.Code == firstc.NextSibling.DataAtom {
					// pre.code code 每个 code 为一行的结构，需要在 code 中间插入换行
					for c := firstc.NextSibling; nil != c; c = c.NextSibling {
						c.InsertBefore(&html.Node{DataAtom: atom.Br})
					}
				}
				if nil != firstc.FirstChild && atom.Span == firstc.FirstChild.DataAtom {
					// pre.code.span 每个 span 为一行的结构，需要在 span 中间插入换行
					for c := firstc.FirstChild.NextSibling; nil != c; c = c.NextSibling {
						if strings.Contains(util.DomAttrValue(c, "class"), "token-line") {
							c.InsertBefore(&html.Node{DataAtom: atom.Br})
						}
					}
				}

				if nil != firstc.FirstChild && atom.Ol == firstc.FirstChild.DataAtom {
					// CSDN 代码块：pre.code.ol.li
					for li := firstc.FirstChild.FirstChild; nil != li; li = li.NextSibling {
						if li != firstc.FirstChild.FirstChild {
							li.InsertBefore(&html.Node{DataAtom: atom.Br})
						}
					}
				}
				if nil != n.LastChild && atom.Ul == n.LastChild.DataAtom {
					// CSDN 代码块：pre.code,ul
					n.LastChild.Unlink() // 去掉最后一个代码行号子块 https://github.com/siyuan-note/siyuan/issues/5564
				}
			}

			if atom.Pre == firstc.DataAtom && nil != firstc.FirstChild {
				// pre.code code 每个 code 为一行的结构，需要在 code 中间插入换行
				for c := firstc.FirstChild.NextSibling; nil != c; c = c.NextSibling {
					c.InsertBefore(&html.Node{DataAtom: atom.Br})
				}
			}

			if atom.P == firstc.DataAtom {
				// 避免下面 util.DomText 把 p 转换为两个换行
				firstc.DataAtom = atom.Div
			}

			buf := &bytes.Buffer{}
			buf.WriteString(util.DomText(n))
			tokens := buf.Bytes()
			tokens = bytes.ReplaceAll(tokens, []byte("\u00A0"), []byte(" "))
			tokens = bytes.TrimSuffix(tokens, []byte("\n"+editor.Zwsp))
			content := &ast.Node{Type: ast.NodeCodeBlockCode, Tokens: tokens}
			node.AppendChild(content)
			node.AppendChild(&ast.Node{Type: ast.NodeCodeBlockFenceCloseMarker, Tokens: util.StrToBytes("```"), CodeBlockFenceLen: 3})

			if tree.Context.Tip.ParentIs(ast.NodeTable) {
				// 如果表格中只有一行一列，那么丢弃表格直接使用代码块
				// Improve HTML parsing code blocks https://github.com/siyuan-note/siyuan/issues/11068
				for table := tree.Context.Tip.Parent; nil != table; table = table.Parent {
					if ast.NodeTable == table.Type {
						if nil != table.FirstChild && table.FirstChild == table.LastChild && ast.NodeTableHead == table.FirstChild.Type &&
							table.FirstChild.FirstChild == table.FirstChild.LastChild &&
							nil != table.FirstChild.FirstChild.FirstChild && ast.NodeTableCell == table.FirstChild.FirstChild.FirstChild.Type {
							table.InsertBefore(node)
							table.Unlink()
							tree.Context.Tip = node

							parent := n.Parent
							for i := 0; i < 32; i++ {
								if nil == parent {
									break
								}

								class := util.DomAttrValue(parent, "class")
								if strings.Contains(class, "language-") {
									node.ChildByType(ast.NodeCodeBlockFenceInfoMarker).CodeBlockInfo = []byte(class[strings.Index(class, "language-")+len("language-"):])
									break
								} else if strings.Contains(class, "highlight ") {
									node.ChildByType(ast.NodeCodeBlockFenceInfoMarker).CodeBlockInfo = []byte(class[strings.Index(class, "highlight ")+len("highlight "):])
									break
								}
								parent = parent.Parent
							}

							return
						}
					}
				}

				// 表格中不支持添加块级元素，所以这里只能将其转换为多个行级代码元素
				lines := bytes.Split(content.Tokens, []byte("\n"))
				for i, line := range lines {
					if 0 < len(line) {
						code := &ast.Node{Type: ast.NodeCodeSpan}
						code.AppendChild(&ast.Node{Type: ast.NodeCodeSpanOpenMarker, Tokens: []byte("`")})
						code.AppendChild(&ast.Node{Type: ast.NodeCodeSpanContent, Tokens: line})
						code.AppendChild(&ast.Node{Type: ast.NodeCodeSpanCloseMarker, Tokens: []byte("`")})
						tree.Context.Tip.AppendChild(code)
						if i < len(lines)-1 {
							if tree.Context.ParseOption.ProtyleWYSIWYG {
								tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeBr})
							} else {
								tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeHardBreak, Tokens: []byte("\n")})
							}
						}
					}
				}
			} else {
				tree.Context.Tip.AppendChild(node)
			}
		} else {
			node.Type = ast.NodeHTMLBlock
			node.Tokens = util.DomHTML(n)
			tree.Context.Tip.AppendChild(node)
		}
		return
	case atom.Em, atom.I:
		text := util.DomText(n)
		if "" == strings.TrimSpace(text) {
			break
		}

		if ast.NodeEmphasis == tree.Context.Tip.Type || tree.Context.Tip.ParentIs(ast.NodeEmphasis) {
			break
		}

		if nil != tree.Context.Tip.LastChild && (ast.NodeStrong == tree.Context.Tip.LastChild.Type || ast.NodeEmphasis == tree.Context.Tip.LastChild.Type) {
			// 在两个相邻的加粗或者斜体之间插入零宽空格，避免标记符重复
			tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(editor.Zwsp)})
		}

		if (!lute.ParseOptions.InlineAsterisk || !lute.ParseOptions.InlineUnderscore) && !lute.ParseOptions.HTMLTag2TextMark {
			node.Type = ast.NodeHTMLTag
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagOpen, Tokens: util.StrToBytes("<em>")})
		} else {
			node.Type = ast.NodeEmphasis
			node.AppendChild(&ast.Node{Type: ast.NodeEmA6kOpenMarker, Tokens: util.StrToBytes("*")})
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Strong, atom.B:
		text := util.DomText(n)
		if "" == strings.TrimSpace(text) {
			break
		}

		if ast.NodeStrong == tree.Context.Tip.Type || tree.Context.Tip.ParentIs(ast.NodeStrong) {
			break
		}

		if nil != tree.Context.Tip.LastChild && (ast.NodeStrong == tree.Context.Tip.LastChild.Type || ast.NodeEmphasis == tree.Context.Tip.LastChild.Type) {
			tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(editor.Zwsp)})
		}

		if (!lute.ParseOptions.InlineAsterisk || !lute.ParseOptions.InlineUnderscore) && !lute.ParseOptions.HTMLTag2TextMark {
			node.Type = ast.NodeHTMLTag
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagOpen, Tokens: util.StrToBytes("<strong>")})
		} else {
			node.Type = ast.NodeStrong
			node.AppendChild(&ast.Node{Type: ast.NodeStrongA6kOpenMarker, Tokens: util.StrToBytes("**")})
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Code:
		removeDOMComments(n)
		if nil == n.FirstChild {
			return
		}

		if nil != tree.Context.Tip.LastChild && ast.NodeCodeSpan == tree.Context.Tip.LastChild.Type {
			tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(editor.Zwsp)})
		}

		code := util.DomHTML(n)
		if bytes.Contains(code, []byte(">")) {
			code = code[bytes.Index(code, []byte(">"))+1:]
		}
		code = bytes.TrimSuffix(code, []byte("</code>"))

		if codeTextOnly(n) {
			// 代码中的文本修饰元素仅影响 HTML 展示，转换时使用可见文本 https://github.com/siyuan-note/siyuan/issues/18505
			code = []byte(util.DomText(n))
			code = bytes.ReplaceAll(code, []byte("\u00A0"), []byte(" "))
			code = bytes.ReplaceAll(code, []byte("\n"), []byte(" "))
		}

		content := &ast.Node{Type: ast.NodeCodeSpanContent, Tokens: code}
		node.Type = ast.NodeCodeSpan
		if bytes.Contains(code, []byte("```")) {
			node.CodeMarkerLen = 2
		} else if bytes.Contains(code, []byte("``")) {
			node.CodeMarkerLen = 1
		} else if bytes.Contains(code, []byte("`")) {
			node.CodeMarkerLen = 2
		}
		node.AppendChild(&ast.Node{Type: ast.NodeCodeSpanOpenMarker, Tokens: []byte("`")})
		if bytes.Contains(code, []byte("``")) {
			content.Tokens = append([]byte(" "), content.Tokens...)
		}
		node.AppendChild(content)
		if bytes.Contains(code, []byte("``")) {
			content.Tokens = append(content.Tokens, ' ')
		}
		node.AppendChild(&ast.Node{Type: ast.NodeCodeSpanCloseMarker, Tokens: []byte("`")})
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
		return
	case atom.Br:
		if ast.NodeLink == tree.Context.Tip.Type || ast.NodeHeading == tree.Context.Tip.Type {
			break
		}

		if nil == n.NextSibling {
			break
		}

		if tree.Context.ParseOption.ProtyleWYSIWYG && lute.parentIs(n, atom.Table) {
			node.Type = ast.NodeBr
		} else {
			node.Type = ast.NodeHardBreak
			node.Tokens = util.StrToBytes("\n")
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.A:
		node.Type = ast.NodeLink
		text := strings.TrimSpace(util.DomText(n))
		if "" == text && nil != n.Parent && lute.parentIs(n, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Div, atom.Section) && nil == util.DomChildrenByType(n, atom.Img) {
			// 丢弃标题中文本为空的链接，这样的链接是没有锚文本的锚点
			// https://github.com/Vanessa219/vditor/issues/359
			// https://github.com/siyuan-note/siyuan/issues/11445
			return
		}
		if "" == text && nil == n.FirstChild {
			// 剪藏时过滤空的超链接 https://github.com/siyuan-note/siyuan/issues/5686
			return
		}

		if nil != n.FirstChild && atom.Img == n.FirstChild.DataAtom && strings.Contains(util.DomAttrValue(n.FirstChild, "src"), "wikimedia.org") {
			// Wikipedia 链接嵌套图片的情况只保留图片
			break
		}

		node.AppendChild(&ast.Node{Type: ast.NodeOpenBracket})
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Img:
		imgClass := util.DomAttrValue(n, "class")
		imgAlt := util.DomAttrValue(n, "alt")
		if "emoji" == imgClass {
			if e := parse.EmojiUnicodeAlias[imgAlt]; "" != e {
				// 直接使用 alt 值（即 emoji 字符）https://github.com/siyuan-note/siyuan/issues/13342
				node.Type = ast.NodeText
				node.Tokens = []byte(imgAlt)
			} else {
				node.Type = ast.NodeEmoji
				emojiImg := &ast.Node{Type: ast.NodeEmojiImg, Tokens: tree.EmojiImgTokens(imgAlt, util.DomAttrValue(n, "src"))}
				emojiImg.AppendChild(&ast.Node{Type: ast.NodeEmojiAlias, Tokens: util.StrToBytes(":" + imgAlt + ":")})
				node.AppendChild(emojiImg)
			}
		} else {
			node.Type = ast.NodeImage
			node.AppendChild(&ast.Node{Type: ast.NodeBang})
			node.AppendChild(&ast.Node{Type: ast.NodeOpenBracket})
			if "" != imgAlt {
				imgAlt = strings.TrimSpace(imgAlt)
				imgAlt = strings.ReplaceAll(imgAlt, "]", "")
				imgAlt = strings.ReplaceAll(imgAlt, "\n", " ")
				imgAlt = strings.ReplaceAll(imgAlt, "动图封面", "动图")
				node.AppendChild(&ast.Node{Type: ast.NodeLinkText, Tokens: util.StrToBytes(imgAlt)})
			}
			node.AppendChild(&ast.Node{Type: ast.NodeCloseBracket})
			node.AppendChild(&ast.Node{Type: ast.NodeOpenParen})
			src := util.DomAttrValue(n, "src")
			if strings.Contains(class, "ztext-gif") && strings.Contains(src, "zhimg.com") {
				// 处理知乎动图
				src = strings.Replace(src, ".jpg", ".webp", 1)
			}

			if strings.HasPrefix(src, "data:image") || strings.HasSuffix(src, "img-loading.svg") {
				// 处理可能存在的预加载情况
				if dataSrc := util.DomAttrValue(n, "data-src"); "" != dataSrc {
					if strings.HasPrefix(dataSrc, "http://") || strings.HasPrefix(dataSrc, "https://") {
						src = dataSrc
					}
				}
			}

			// 处理使用 data-original 属性的情况 https://github.com/siyuan-note/siyuan/issues/11826
			dataOriginal := util.DomAttrValue(n, "data-original")
			if "" != dataOriginal && !strings.HasPrefix(dataOriginal, "/") {
				if "" == src || !strings.HasSuffix(src, ".gif") {
					src = dataOriginal
				}
			}

			if "" == src {
				// 处理使用 srcset 属性的情况
				if srcset := util.DomAttrValue(n, "srcset"); "" != srcset {
					if strings.Contains(srcset, ",") {
						src = strings.Split(srcset, ",")[len(strings.Split(srcset, ","))-1]
						src = strings.TrimSpace(src)
						if strings.Contains(src, " ") {
							src = strings.TrimSpace(strings.Split(src, " ")[0])
						}
					} else {
						src = strings.TrimSpace(src)
						if strings.Contains(src, " ") {
							src = strings.TrimSpace(strings.Split(srcset, " ")[0])
						}
					}
				}
			}

			// Wikipedia 使用图片原图 https://github.com/siyuan-note/siyuan/issues/11640
			if strings.Contains(src, "wikipedia/commons/thumb/") {
				ext := path.Ext(src)
				if strings.Contains(src, ".svg.png") {
					ext = ".svg"
				}
				if idx := strings.Index(src, ext+"/"); 0 < idx {
					src = src[:idx+len(ext)]
					src = strings.ReplaceAll(src, "/commons/thumb/", "/commons/")
				}
			}

			node.AppendChild(&ast.Node{Type: ast.NodeLinkDest, Tokens: util.StrToBytes(src)})
			var linkTitle string

			var figcaption *html.Node
			for next := n.NextSibling; nil != next; next = next.NextSibling {
				if html.TextNode == next.Type && "" == strings.TrimSpace(next.Data) {
					continue
				}

				if atom.Figcaption == next.DataAtom {
					figcaption = next
					break
				}
			}

			if nil != figcaption {
				linkTitle = util.DomText(figcaption)
				figcaption.Unlink()
			}
			if "" == linkTitle {
				linkTitle = util.DomAttrValue(n, "title")
			}
			linkTitle = strings.TrimSpace(linkTitle)
			if "" != linkTitle && "null" != linkTitle && "undefined" != linkTitle {
				node.AppendChild(&ast.Node{Type: ast.NodeLinkSpace})
				node.AppendChild(&ast.Node{Type: ast.NodeLinkTitle, Tokens: []byte(linkTitle)})
			}
			node.AppendChild(&ast.Node{Type: ast.NodeCloseParen})

			if width := strings.TrimSpace(util.DomAttrValue(n, "width")); "" != width {
				if util.IsDigit(width) {
					width += "px"
				}
				style := "width: " + width + ";"
				ial := &ast.Node{Type: ast.NodeKramdownSpanIAL, Tokens: parse.IAL2Tokens([][]string{{"style", style}})}
				node.SetIALAttr("style", style)
				node.InsertAfter(ial)
			} else {
				if height := strings.TrimSpace(util.DomAttrValue(n, "height")); "" != height {
					if util.IsDigit(height) {
						height += "px"
					}
					style := "height: " + height + ";"
					ial := &ast.Node{Type: ast.NodeKramdownSpanIAL, Tokens: parse.IAL2Tokens([][]string{{"style", style}})}
					node.SetIALAttr("style", style)
					node.InsertAfter(ial)
				}
			}
		}

		if ast.NodeDocument == tree.Context.Tip.Type {
			p := &ast.Node{Type: ast.NodeParagraph}
			tree.Context.Tip.AppendChild(p)
			tree.Context.Tip = p
			defer tree.Context.ParentTip()
		}

		ial := node.Next
		tree.Context.Tip.AppendChild(node)
		if nil != ial {
			tree.Context.Tip.AppendChild(ial)
		}

		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Input:
		node.Type = ast.NodeTaskListItemMarker
		node.ReviveFromDataTask(util.DomAttrValue(n, "data-task"), lute.hasAttr(n, "checked"))
		tree.Context.Tip.AppendChild(node)
		if nil != node.Parent.Parent {
			if nil == node.Parent.Parent.ListData {
				node.Parent.Parent.ListData = &ast.ListData{Typ: 3}
			} else {
				node.Parent.Parent.ListData.Typ = 3
			}
		}
	case atom.Del, atom.S, atom.Strike:
		if !lute.ParseOptions.GFMStrikethrough && !lute.ParseOptions.HTMLTag2TextMark {
			node.Type = ast.NodeHTMLTag
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagOpen, Tokens: util.StrToBytes("<s>")})
		} else {
			node.Type = ast.NodeStrikethrough
			node.AppendChild(&ast.Node{Type: ast.NodeStrikethrough2OpenMarker, Tokens: util.StrToBytes("~~")})
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.U:
		if lute.ParseOptions.ProtyleWYSIWYG {
			// 使用原生下划线节点，使嵌套文本的样式属性参与平铺转换。
			node.Type = ast.NodeUnderline
			node.AppendChild(&ast.Node{Type: ast.NodeUnderlineOpenMarker})
		} else {
			node.Type = ast.NodeHTMLTag
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagOpen, Tokens: util.StrToBytes("<u>")})
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Mark:
		if !lute.ParseOptions.Mark && !lute.ParseOptions.HTMLTag2TextMark {
			node.Type = ast.NodeHTMLTag
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagOpen, Tokens: util.StrToBytes("<mark>")})
		} else {
			node.Type = ast.NodeMark
			node.AppendChild(&ast.Node{Type: ast.NodeMark2OpenMarker, Tokens: util.StrToBytes("==")})
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Sup:
		if !lute.ParseOptions.Sup && !lute.ParseOptions.HTMLTag2TextMark {
			node.Type = ast.NodeHTMLTag
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagOpen, Tokens: util.StrToBytes("<sup>")})
		} else {
			node.Type = ast.NodeSup
			node.AppendChild(&ast.Node{Type: ast.NodeSupOpenMarker})
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Sub:
		if !lute.ParseOptions.Sub && !lute.ParseOptions.HTMLTag2TextMark {
			node.Type = ast.NodeHTMLTag
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagOpen, Tokens: util.StrToBytes("<sub>")})
		} else {
			node.Type = ast.NodeSub
			node.AppendChild(&ast.Node{Type: ast.NodeSubOpenMarker})
		}
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Table:
		node.Type = ast.NodeTable
		var tableAligns []int
		if nil != n.FirstChild && nil != n.FirstChild.FirstChild && nil != n.FirstChild.FirstChild.FirstChild {
			for th := n.FirstChild.FirstChild.FirstChild; nil != th; th = th.NextSibling {
				align := util.DomAttrValue(th, "align")
				switch align {
				case "left":
					tableAligns = append(tableAligns, 1)
				case "center":
					tableAligns = append(tableAligns, 2)
				case "right":
					tableAligns = append(tableAligns, 3)
				default:
					tableAligns = append(tableAligns, 0)
				}
			}
		}

		if nil != tree.Context.Tip.LastChild && !tree.Context.Tip.LastChild.IsBlock() {
			// 如果上一个节点不是块级元素，那么需要先添加一个换行节点 Improve HTML table clipping https://github.com/siyuan-note/siyuan/issues/15307
			tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeHardBreak})
		}

		node.TableAligns = tableAligns
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Thead:
		if nil == n.FirstChild {
			break
		}

		tbodys := util.DomChildrenByType(n.Parent, atom.Tbody)
		if 0 < len(tbodys) {
			tbody := tbodys[0]
			// 找到最多的 td 数
			var tdCount int
			for tr := tbody.FirstChild; nil != tr; tr = tr.NextSibling {
				if atom.Tr != tr.DataAtom {
					continue
				}

				var count int
				for td := tr.FirstChild; nil != td; td = td.NextSibling {
					if atom.Td == td.DataAtom {
						count++
					}
				}

				if count > tdCount {
					tdCount = count
				}
			}

			// 补全 thead 中 tr 的 th
			for tr := n.FirstChild; nil != tr; tr = tr.NextSibling {
				if atom.Tr != tr.DataAtom {
					continue
				}

				var count int
				for td := tr.FirstChild; nil != td; td = td.NextSibling {
					if atom.Th == td.DataAtom || atom.Td == td.DataAtom {
						count++
					}
				}

				if count < tdCount {
					for i := count; i < tdCount; i++ {
						th := &html.Node{Data: "th", DataAtom: atom.Th, Type: html.ElementNode}
						tr.AppendChild(th)
					}
				}
			}
		}

		node.Type = ast.NodeTableHead
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Tbody:
	case atom.Tr:
		if nil == n.FirstChild {
			break
		}
		table := n.Parent.Parent
		node.Type = ast.NodeTableRow
		// 外部 HTML 只引入行高，避免把网页复制时附带的整套计算样式写入表格。
		for _, declaration := range strings.Split(util.DomAttrValue(n, "style"), ";") {
			property, value, found := strings.Cut(declaration, ":")
			if found && strings.EqualFold(strings.TrimSpace(property), "height") && "" != strings.TrimSpace(value) {
				node.SetIALAttr("style", parse.StyleValue("height: "+strings.TrimSpace(value)+";"))
			}
		}

		if nil == tree.Context.Tip.ChildByType(ast.NodeTableHead) && 1 > len(util.DomChildrenByType(table, atom.Thead)) {
			// 补全 thead 节点
			thead := &ast.Node{Type: ast.NodeTableHead}
			tree.Context.Tip.AppendChild(thead)
			tree.Context.Tip = thead
			defer tree.Context.ParentTip()
		}

		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Th, atom.Td:
		node.Type = ast.NodeTableCell
		node.TableCellAlign = parse.TableCellAlignValue(util.DomAttrValue(n, "align"), util.DomAttrValue(n, "style"))
		tree.Context.Tip.AppendChild(node)
		setTableCellSpanIAL(node, n)
		for _, attr := range n.Attr {
			if ast.TableCellRichAttribute == attr.Key {
				node.TableCellRich = ast.DecodeTableCellRich(attr.Val)
				_ = parse.ApplyTableCellRichProjection(node)
				return
			}
		}
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	case atom.Colgroup, atom.Col:
		return
	case atom.Span, atom.Small:
		class := util.DomAttrValue(n, "class")
		if "fn__space5" == class {
			return
		}

		if "tip" == class {
			// 转换为行级备注 https://github.com/siyuan-note/siyuan/issues/13998
			if nil != tree.Context.Tip.LastChild && ast.NodeText == tree.Context.Tip.LastChild.Type {
				tree.Context.Tip.LastChild.Type = ast.NodeTextMark
				tree.Context.Tip.LastChild.TextMarkType = "inline-memo"
				tree.Context.Tip.LastChild.TextMarkTextContent = tree.Context.Tip.LastChild.TokensStr()
				tree.Context.Tip.LastChild.TextMarkInlineMemoContent = util.DomText(n)
				if nil != tree.Context.Tip.LastChild.Previous && ast.NodeText == tree.Context.Tip.LastChild.Previous.Type {
					tree.Context.Tip.LastChild.Previous.Tokens = bytes.TrimSpace(tree.Context.Tip.LastChild.Previous.Tokens)
					if 0 == len(tree.Context.Tip.LastChild.Previous.Tokens) {
						tree.Context.Tip.LastChild.Previous.Unlink()
					}
				}
				return
			}
		}

		if title := strings.TrimSpace(util.DomAttrValue(n, "title")); "" != title && tree.Context.Tip.IsBlock() {
			// 转换为行级备注 https://github.com/siyuan-note/siyuan/issues/13998
			node.Type = ast.NodeTextMark
			node.TextMarkType = "inline-memo"
			node.TextMarkTextContent = util.DomText(n)
			node.TextMarkInlineMemoContent = title
			tree.Context.Tip.AppendChild(node)
			if nil != tree.Context.Tip.LastChild.Previous && ast.NodeText == tree.Context.Tip.LastChild.Previous.Type {
				tree.Context.Tip.LastChild.Previous.Tokens = bytes.TrimSpace(tree.Context.Tip.LastChild.Previous.Tokens)
				if 0 == len(tree.Context.Tip.LastChild.Previous.Tokens) {
					tree.Context.Tip.LastChild.Previous.Unlink()
				}
			}
			return
		}

		// Improve inline elements pasting https://github.com/siyuan-note/siyuan/issues/11740
		dataType := util.DomAttrValue(n, "data-type")
		if strings.Contains(dataType, " ") {
			node.Type = ast.NodeTextMark
			node.TextMarkType = dataType
			node.TextMarkTextContent = util.DomText(n)
			tree.Context.Tip.AppendChild(node)
			return
		} else {
			dataType = strings.Split(dataType, " ")[0] // 简化为只处理第一个类型
			switch dataType {
			case "inline-math":
				mathContent := util.DomAttrValue(n, "data-content")
				appendInlineMath(tree, mathContent)
				return
			case "code":
				if nil != tree.Context.Tip.LastChild && ast.NodeCodeSpan == tree.Context.Tip.LastChild.Type {
					tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(editor.Zwsp)})
				}

				code := &ast.Node{Type: ast.NodeCodeSpan}
				content := util.StrToBytes(util.DomText(n))
				code.AppendChild(&ast.Node{Type: ast.NodeCodeSpanOpenMarker, Tokens: []byte("`")})
				code.AppendChild(&ast.Node{Type: ast.NodeCodeSpanContent, Tokens: content})
				code.AppendChild(&ast.Node{Type: ast.NodeCodeSpanCloseMarker, Tokens: []byte("`")})
				tree.Context.Tip.AppendChild(code)
				return
			case "tag":
				tag := &ast.Node{Type: ast.NodeTag}
				tag.AppendChild(&ast.Node{Type: ast.NodeTagOpenMarker, Tokens: util.StrToBytes("#")})
				tag.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				tag.AppendChild(&ast.Node{Type: ast.NodeTagCloseMarker, Tokens: util.StrToBytes("#")})
				tree.Context.Tip.AppendChild(tag)
				return
			case "kbd":
				if nil != tree.Context.Tip.LastChild && ast.NodeKbd == tree.Context.Tip.LastChild.Type {
					tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(editor.Zwsp)})
				}

				kbd := &ast.Node{Type: ast.NodeKbd}
				kbd.AppendChild(&ast.Node{Type: ast.NodeKbdOpenMarker})
				kbd.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				kbd.AppendChild(&ast.Node{Type: ast.NodeKbdCloseMarker})
				tree.Context.Tip.AppendChild(kbd)
				return
			case "sub":
				sub := &ast.Node{Type: ast.NodeSub}
				sub.AppendChild(&ast.Node{Type: ast.NodeSubOpenMarker})
				sub.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				sub.AppendChild(&ast.Node{Type: ast.NodeSubCloseMarker})
				tree.Context.Tip.AppendChild(sub)
				return
			case "sup":
				sup := &ast.Node{Type: ast.NodeSup}
				sup.AppendChild(&ast.Node{Type: ast.NodeSupOpenMarker})
				sup.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				sup.AppendChild(&ast.Node{Type: ast.NodeSupCloseMarker})
				tree.Context.Tip.AppendChild(sup)
				return
			case "mark":
				mark := &ast.Node{Type: ast.NodeMark}
				mark.AppendChild(&ast.Node{Type: ast.NodeMark2OpenMarker, Tokens: util.StrToBytes("==")})
				mark.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				mark.AppendChild(&ast.Node{Type: ast.NodeMark2CloseMarker, Tokens: util.StrToBytes("==")})
				tree.Context.Tip.AppendChild(mark)
				return
			case "s":
				s := &ast.Node{Type: ast.NodeStrikethrough}
				s.AppendChild(&ast.Node{Type: ast.NodeStrikethrough2OpenMarker, Tokens: util.StrToBytes("~~")})
				s.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				s.AppendChild(&ast.Node{Type: ast.NodeStrikethrough2CloseMarker, Tokens: util.StrToBytes("~~")})
				tree.Context.Tip.AppendChild(s)
				return
			case "u":
				u := &ast.Node{Type: ast.NodeUnderline}
				u.AppendChild(&ast.Node{Type: ast.NodeUnderlineOpenMarker})
				u.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				u.AppendChild(&ast.Node{Type: ast.NodeUnderlineCloseMarker})
				tree.Context.Tip.AppendChild(u)
				return
			case "em":
				em := &ast.Node{Type: ast.NodeEmphasis}
				em.AppendChild(&ast.Node{Type: ast.NodeEmA6kOpenMarker, Tokens: util.StrToBytes("*")})
				em.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				em.AppendChild(&ast.Node{Type: ast.NodeEmA6kCloseMarker, Tokens: util.StrToBytes("*")})
				tree.Context.Tip.AppendChild(em)
				return
			case "strong":
				strong := &ast.Node{Type: ast.NodeStrong}
				strong.AppendChild(&ast.Node{Type: ast.NodeStrongA6kOpenMarker, Tokens: util.StrToBytes("**")})
				strong.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
				strong.AppendChild(&ast.Node{Type: ast.NodeStrongA6kCloseMarker, Tokens: util.StrToBytes("**")})
				tree.Context.Tip.AppendChild(strong)
				return
			case "block-ref":
				ref := &ast.Node{Type: ast.NodeBlockRef}
				ref.AppendChild(&ast.Node{Type: ast.NodeOpenParen})
				ref.AppendChild(&ast.Node{Type: ast.NodeOpenParen})
				ref.AppendChild(&ast.Node{Type: ast.NodeBlockRefID, Tokens: util.StrToBytes(util.DomAttrValue(n, "data-id"))})
				ref.AppendChild(&ast.Node{Type: ast.NodeBlockRefSpace})
				if "s" == util.DomAttrValue(n, "data-subtype") {
					ref.AppendChild(&ast.Node{Type: ast.NodeBlockRefText, Tokens: util.StrToBytes(util.DomText(n))})
				} else {
					ref.AppendChild(&ast.Node{Type: ast.NodeBlockRefDynamicText, Tokens: util.StrToBytes(util.DomText(n))})
				}
				ref.AppendChild(&ast.Node{Type: ast.NodeCloseParen})
				ref.AppendChild(&ast.Node{Type: ast.NodeCloseParen})

				tree.Context.Tip.AppendChild(ref)
				return
			}
		}

		if tex := strings.TrimSpace(util.DomAttrValue(n, "data-tex")); "" != tex &&
			slices.Contains(strings.Fields(class), "language-math") {
			if nil != util.DomChildByTypeAndClass(n, atom.Span, "katex-display") ||
				nil != util.DomChildByTypeAndClass(n, atom.Span, "MathJax_SVG_Display") {
				appendMathBlock(tree, tex)
			} else {
				appendInlineMath(tree, tex)
			}
			return
		}

		if strings.Contains(class, "katex") {
			if tex, block := kaTeXFormula(n); "" != tex {
				if block {
					appendMathBlock(tree, tex)
				} else {
					appendInlineMath(tree, tex)
				}
				return
			}
		}

		// The browser extension supports Zhihu formula https://github.com/siyuan-note/siyuan/issues/5599
		if tex := strings.TrimSpace(util.DomAttrValue(n, "data-tex")); "" != tex {
			if (strings.Contains(util.DomAttrValue(n, "class"), "math-inline") && ((nil != n.PrevSibling || nil != n.NextSibling) || lute.parentIs(n, atom.Table))) ||
				(nil != n.Parent && strings.Contains(util.DomAttrValue(n.Parent, "class"), "math-inline")) {
				appendInlineMath(tree, tex)
				return
			}

			parentInline := nil != n.Parent && (lute.parentIs(n, atom.Strong, atom.Em, atom.I, atom.B, atom.Span, atom.Td, atom.Th) || strings.Contains(util.DomAttrValue(n.Parent, "class"), "inline"))
			if parentInline && atom.Span == n.DataAtom && nil == n.PrevSibling && (nil == n.NextSibling || (html.TextNode == n.NextSibling.Type && "" == strings.TrimSpace(util.DomText(n.NextSibling)))) &&
				nil == n.Parent.PrevSibling && (nil == n.Parent.NextSibling || (html.TextNode == n.Parent.NextSibling.Type && "" == strings.TrimSpace(util.DomText(n.Parent.NextSibling)))) {
				appendMathBlock(tree, tex)
				return
			}

			if !parentInline && nil == n.PrevSibling && (nil == n.NextSibling || (html.TextNode == n.NextSibling.Type && "" == strings.TrimSpace(util.DomText(n.NextSibling)))) {
				appendMathBlock(tree, tex)
				return
			}

			if !parentInline {
				parentBlock := nil != n.Parent && (lute.parentIs(n, atom.Div, atom.Section, atom.P) || strings.Contains(util.DomAttrValue(n.Parent, "class"), "block"))
				if parentBlock && atom.Span == n.DataAtom && nil == n.PrevSibling && (nil == n.NextSibling || (html.TextNode == n.NextSibling.Type && "" == strings.TrimSpace(util.DomText(n.NextSibling)))) {
					appendMathBlock(tree, tex)
					return
				}
			}

			if atom.Span == n.DataAtom && "katex-display" == util.DomAttrValue(n, "class") ||
				nil != util.DomChildByTypeAndClass(n, atom.Span, "MathJax_SVG_Display") {
				appendMathBlock(tree, tex)
				return
			}

			if strings.HasSuffix(strings.TrimSpace(tex), "\\\\") || strings.Contains(tex, "\n") || strings.Contains(tex, "\\tag{") {
				appendMathBlock(tree, tex)
			} else {
				appendInlineMath(tree, tex)
			}
			return
		}

		// The browser extension supports CSDN formula https://github.com/siyuan-note/siyuan/issues/5624
		if strings.Contains(strings.ToLower(strings.TrimSpace(util.DomAttrValue(n, "class"))), "katex") {
			if span := util.DomChildByTypeAndClass(n, atom.Span, "katex-mathml"); nil != span {
				if tex := util.DomText(span.FirstChild); "" != tex {
					tex = strings.TrimSpace(tex)
					for strings.Contains(tex, "\n ") {
						tex = strings.ReplaceAll(tex, "\n ", "\n")
					}
					// 根据最后 4 个换行符分隔公式内容
					if idx := strings.LastIndex(tex, "\n\n\n\n"); 0 < idx {
						tex = tex[idx+4:]
						tex = strings.TrimSpace(tex)
						appendInlineMath(tree, tex)
						return
					}
				}
			}
		}
		if strings.Contains(strings.ToLower(strings.TrimSpace(util.DomAttrValue(n, "class"))), "mathjax") {
			scripts := util.DomChildrenByType(n, atom.Script)
			if 0 < len(scripts) {
				script := scripts[0]
				if tex := util.DomText(script.FirstChild); "" != tex {
					appendInlineMath(tree, tex)
					return
				}
			}
			return
		}

		style := util.DomAttrValue(n, "style")
		if textStyle == "" && strings.Contains(style, "underline") {
			text := util.DomText(n)
			if "" == text {
				break
			}

			if nil != tree.Context.Tip.LastChild && ast.NodeHTMLTag != tree.Context.Tip.LastChild.Type {
				if ast.NodeUnderline == tree.Context.Tip.Type || tree.Context.Tip.ParentIs(ast.NodeUnderline) {
					break
				}

				u := &ast.Node{Type: ast.NodeUnderline}
				u.AppendChild(&ast.Node{Type: ast.NodeUnderlineOpenMarker})
				u.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(text)})
				u.AppendChild(&ast.Node{Type: ast.NodeUnderlineCloseMarker})
				tree.Context.Tip.AppendChild(u)
				return
			}
		}

		if textStyle == "" && strings.Contains(style, "bold") {
			text := util.DomText(n)
			if "" == text {
				break
			}

			if nil != tree.Context.Tip.LastChild && ast.NodeHTMLTag != tree.Context.Tip.LastChild.Type {
				if ast.NodeStrong == tree.Context.Tip.Type || tree.Context.Tip.ParentIs(ast.NodeStrong) {
					break
				}

				if ast.NodeStrong == tree.Context.Tip.LastChild.Type {
					if nil != tree.Context.Tip.LastChild.LastChild.Previous && ast.NodeText == tree.Context.Tip.LastChild.LastChild.Previous.Type {
						tree.Context.Tip.LastChild.LastChild.Previous.Tokens = append(tree.Context.Tip.LastChild.LastChild.Previous.Tokens, text...)
						return
					}
				}

				strong := &ast.Node{Type: ast.NodeStrong}
				strong.AppendChild(&ast.Node{Type: ast.NodeStrongA6kOpenMarker, Tokens: util.StrToBytes("**")})
				strong.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(text)})
				strong.AppendChild(&ast.Node{Type: ast.NodeStrongA6kCloseMarker, Tokens: util.StrToBytes("**")})
				tree.Context.Tip.AppendChild(strong)
				return
			}
		}
	case atom.Kbd:
		if nil != tree.Context.Tip.LastChild && ast.NodeKbd == tree.Context.Tip.LastChild.Type {
			tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(editor.Zwsp)})
		}

		kbd := &ast.Node{Type: ast.NodeKbd}
		kbd.AppendChild(&ast.Node{Type: ast.NodeKbdOpenMarker})
		kbd.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(util.DomText(n))})
		kbd.AppendChild(&ast.Node{Type: ast.NodeKbdCloseMarker})
		tree.Context.Tip.AppendChild(kbd)
		return
	case atom.Font:
		if lute.ParseOptions.ProtyleWYSIWYG {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				lute.genASTByDOM(c, tree)
			}
			return
		}
		node.Type = ast.NodeText
		tokens := []byte(util.DomText(n))
		for strings.Contains(string(tokens), "\n\n") {
			tokens = bytes.ReplaceAll(tokens, []byte("\n\n"), []byte("\n"))
		}

		for strings.Contains(string(tokens), "\n  ") {
			tokens = bytes.ReplaceAll(tokens, []byte("\n  "), []byte("\n "))
		}
		tokens = bytes.ReplaceAll(tokens, []byte("\n "), []byte("\n"))

		tokens = bytes.ReplaceAll(tokens, []byte("\n"), []byte(" "))
		node.Tokens = tokens
		tree.Context.Tip.AppendChild(node)
		return
	case atom.Details:
		node.Type = ast.NodeList
		node.ListData = &ast.ListData{}
		node.ListData.Tight = true
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
		defer tree.Context.ParentTip()
	case atom.Summary:
		if ast.NodeList != tree.Context.Tip.Type || nil == n.Parent || atom.Details != n.Parent.DataAtom {
			return
		}

		li := &ast.Node{Type: ast.NodeListItem}
		li.ListData = &ast.ListData{Marker: []byte("*"), BulletChar: '*'}
		node.Type = ast.NodeParagraph
		li.AppendChild(node)
		tree.Context.Tip.AppendChild(li)
		tree.Context.Tip = node
	case atom.Iframe, atom.Audio:
		node.Type = ast.NodeHTMLBlock
		node.Tokens = util.DomHTML(n)
		tree.Context.Tip.AppendChild(node)
		return
	case atom.Video:
		node.Type = ast.NodeVideo
		htmlContent := util.DomHTML(n)
		h := util.ParseHTML(string(htmlContent))
		if nil == h {
			return
		}
		videos := util.DomChildrenByType(h, atom.Video)
		if 1 > len(videos) {
			return
		}
		if 1 < len(videos) {
			node.Tokens = htmlContent
			tree.Context.Tip.AppendChild(node)
			return
		}
		video := videos[0]
		sources := util.DomChildrenByType(video, atom.Source)
		if 1 > len(sources) {
			node.Tokens = htmlContent
			tree.Context.Tip.AppendChild(node)
			return
		}

		source := sources[0]
		source.Unlink()
		util.RemoveDomAttrs(video)
		util.SetDomAttrValue(video, "src", util.DomAttrValue(source, "src"))
		util.SetDomAttrValue(video, "controls", "controls")
		node.Tokens = util.DomHTML(video)
		tree.Context.Tip.AppendChild(node)
		return
	case atom.Noscript:
		return
	case atom.Script:
		if tex := util.DomText(n.FirstChild); "" != tex {
			if tree.Context.Tip.IsContainerBlock() ||
				(nil != n.Parent && strings.Contains(util.DomAttrValue(n.Parent, "class"), "math display") && n.Parent.LastChild == n) ||
				strings.Contains(util.DomAttrValue(n, "type"), "mode=display") {
				appendMathBlock(tree, tex)
			} else {
				appendInlineMath(tree, tex)
			}
			return
		}
	case atom.Figcaption:
		if tree.Context.Tip.IsBlock() {
			if nil != tree.Context.Tip.LastChild && ast.NodeImage == tree.Context.Tip.LastChild.Type {
				if closeParen := tree.Context.Tip.LastChild.ChildByType(ast.NodeCloseParen); nil != closeParen {
					if nil != n.FirstChild && atom.Span == n.FirstChild.DataAtom {
						// 单独处理 <figcaption> 中的 <span leaf> 标签的情况 https://github.com/siyuan-note/siyuan/issues/14507
						c := n.FirstChild.FirstChild
						if nil != c {
							c.Unlink()
							n.AppendChild(c)
						}
						n.FirstChild.Unlink()
					}

					if !util.DomExistChildByType(n, atom.A, atom.Span) { // 图片标题不包含非文本元素，包含的话走下面的逻辑，单独作为一个段落
						linkTitle := strings.TrimSpace(util.DomText(n))
						if "" != linkTitle && "null" != linkTitle && "undefined" != linkTitle {
							closeParen.InsertBefore(&ast.Node{Type: ast.NodeLinkSpace})
							closeParen.InsertBefore(&ast.Node{Type: ast.NodeLinkTitle, Tokens: []byte(linkTitle)})
							return
						}
					}
				}
			}

			if ast.NodeDocument != tree.Context.Tip.Type {
				tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeHardBreak})
				break
			}
		}

		node.Type = ast.NodeParagraph
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
	case atom.Figure, atom.Picture:
		if !tree.Context.Tip.IsBlock() {
			break
		}

		node.Type = ast.NodeParagraph
		tree.Context.Tip.AppendChild(node)
		tree.Context.Tip = node
		defer tree.Context.ParentTip()
	default:
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		lute.genASTByDOM(c, tree)
	}

	switch n.DataAtom {
	case atom.Em, atom.I:
		if (!lute.ParseOptions.InlineAsterisk || !lute.ParseOptions.InlineUnderscore) && !lute.ParseOptions.HTMLTag2TextMark {
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagClose, Tokens: util.StrToBytes("</em>")})
		} else {
			node.Type = ast.NodeEmphasis
			node.AppendChild(&ast.Node{Type: ast.NodeEmA6kCloseMarker, Tokens: util.StrToBytes("*")})
		}
		appendSpace(n, tree, lute)
	case atom.Strong, atom.B:
		if (!lute.ParseOptions.InlineAsterisk || !lute.ParseOptions.InlineUnderscore) && !lute.ParseOptions.HTMLTag2TextMark {
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagClose, Tokens: util.StrToBytes("</strong>")})
		} else {
			node.AppendChild(&ast.Node{Type: ast.NodeStrongA6kCloseMarker, Tokens: util.StrToBytes("**")})
		}
		appendSpace(n, tree, lute)
	case atom.A:
		node.AppendChild(&ast.Node{Type: ast.NodeCloseBracket})
		node.AppendChild(&ast.Node{Type: ast.NodeOpenParen})
		node.AppendChild(&ast.Node{Type: ast.NodeLinkDest, Tokens: util.StrToBytes(util.DomAttrValue(n, "href"))})
		linkTitle := util.DomAttrValue(n, "title")
		if "" != linkTitle {
			node.AppendChild(&ast.Node{Type: ast.NodeLinkSpace})
			node.AppendChild(&ast.Node{Type: ast.NodeLinkTitle, Tokens: util.StrToBytes(linkTitle)})
		}
		node.AppendChild(&ast.Node{Type: ast.NodeCloseParen})
	case atom.Del, atom.S, atom.Strike:
		if !lute.ParseOptions.GFMStrikethrough && !lute.ParseOptions.HTMLTag2TextMark {
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagClose, Tokens: util.StrToBytes("</s>")})
		} else {
			node.AppendChild(&ast.Node{Type: ast.NodeStrikethrough2CloseMarker, Tokens: util.StrToBytes("~~")})
		}
		appendSpace(n, tree, lute)
	case atom.U:
		if node.Type == ast.NodeUnderline {
			node.AppendChild(&ast.Node{Type: ast.NodeUnderlineCloseMarker})
		} else {
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagClose, Tokens: util.StrToBytes("</u>")})
		}
	case atom.Mark:
		if !lute.ParseOptions.Mark && !lute.ParseOptions.HTMLTag2TextMark {
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagClose, Tokens: util.StrToBytes("</mark>")})
		} else {
			node.AppendChild(&ast.Node{Type: ast.NodeMark2CloseMarker, Tokens: util.StrToBytes("==")})
		}
		appendSpace(n, tree, lute)
	case atom.Sup:
		if !lute.ParseOptions.Sup && !lute.ParseOptions.HTMLTag2TextMark {
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagClose, Tokens: util.StrToBytes("</sup>")})
		} else {
			node.AppendChild(&ast.Node{Type: ast.NodeSupCloseMarker})
		}
		appendSpace(n, tree, lute)
	case atom.Sub:
		if !lute.ParseOptions.Sub && !lute.ParseOptions.HTMLTag2TextMark {
			node.AppendChild(&ast.Node{Type: ast.NodeHTMLTagClose, Tokens: util.StrToBytes("</sub>")})
		} else {
			node.AppendChild(&ast.Node{Type: ast.NodeSubCloseMarker})
		}
		appendSpace(n, tree, lute)
	case atom.Details:
		tree.Context.ParentTip()
	case atom.Summary:
		tree.Context.ParentTip()
	}
}

func (lute *Lute) genASTByCalloutDOM(n *html.Node, tree *parse.Tree) bool {
	if !lute.ParseOptions.Callout || atom.Div != n.DataAtom || !domClassContains(n, "callout") {
		return false
	}

	typ := strings.TrimSpace(util.DomAttrValue(n, "data-subtype"))
	if "" == typ || strings.ContainsAny(typ, "]\r\n") {
		return false
	}

	info := directDomChildByClass(n, "callout-info")
	content := directDomChildByClass(n, "callout-content")
	if nil == info || nil == content {
		return false
	}

	callout := &ast.Node{Type: ast.NodeCallout, CalloutType: typ}
	if icon := directDomChildByClass(info, "callout-icon"); nil != icon {
		images := util.DomChildrenByType(icon, atom.Img)
		if 0 < len(images) {
			if src := strings.TrimSpace(util.DomAttrValue(images[0], "src")); ast.IsValidCalloutImageSrc(src) {
				callout.CalloutIcon = src
				callout.CalloutIconType = 1
			}
		} else {
			callout.CalloutIcon = strings.TrimSpace(util.DomText(icon))
		}
	}
	if title := directDomChildByClass(info, "callout-title"); nil != title {
		callout.CalloutTitle = strings.TrimSpace(lute.HTML2Md(string(util.DomHTML(title))))
		callout.CalloutTitleExplicit = true
	}

	tree.Context.Tip.AppendChild(callout)
	tree.Context.Tip = callout
	for child := content.FirstChild; nil != child; child = child.NextSibling {
		lute.genASTByDOM(child, tree)
	}
	tree.Context.ParentTip()
	return true
}

func directDomChildByClass(n *html.Node, class string) *html.Node {
	for child := n.FirstChild; nil != child; child = child.NextSibling {
		if domClassContains(child, class) {
			return child
		}
	}
	return nil
}

func domClassContains(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(util.DomAttrValue(n, "class")), class)
}

func normalizeCodeMirrorPre(n *html.Node) {
	content := domDescendantByClass(n, "cm-content")
	if nil == content {
		return
	}

	var lines []string
	for child := content.FirstChild; nil != child; child = child.NextSibling {
		if domClassContains(child, "cm-line") {
			lines = append(lines, strings.TrimSuffix(util.DomText(child), "\n"))
		}
	}
	if 0 == len(lines) {
		return
	}

	code := &html.Node{Data: "code", DataAtom: atom.Code, Type: html.ElementNode}
	if text := strings.Join(lines, "\n"); "" != text {
		code.AppendChild(&html.Node{Data: text, Type: html.TextNode})
	}
	if language := strings.TrimSpace(util.DomAttrValue(content, "data-language")); "" != language {
		util.SetDomAttrValue(code, "class", "language-"+language)
	}
	for nil != n.FirstChild {
		n.FirstChild.Unlink()
	}
	// CodeMirror 使用 cm-line 元素表示代码行，规范化为 pre.code 以保留换行和语言。
	n.AppendChild(code)
}

func domDescendantByClass(n *html.Node, class string) *html.Node {
	for child := n.FirstChild; nil != child; child = child.NextSibling {
		if domClassContains(child, class) {
			return child
		}
		if descendant := domDescendantByClass(child, class); nil != descendant {
			return descendant
		}
	}
	return nil
}

func codeTextOnly(n *html.Node) bool {
	for child := n.FirstChild; nil != child; child = child.NextSibling {
		if html.TextNode == child.Type {
			continue
		}
		if html.ElementNode != child.Type {
			return false
		}
		if dataRender := util.DomAttrValue(child, "data-render"); "1" == dataRender || "2" == dataRender {
			return false
		}
		switch child.DataAtom {
		case atom.Abbr, atom.B, atom.Br, atom.Del, atom.Em, atom.I, atom.Kbd, atom.Mark, atom.P, atom.Q, atom.S,
			atom.Samp, atom.Small, atom.Span, atom.Strike, atom.Strong, atom.Sub, atom.Sup, atom.Time, atom.U, atom.Var:
		default:
			return false
		}
		if !codeTextOnly(child) {
			return false
		}
	}
	return true
}

func removeDOMComments(n *html.Node) {
	for child := n.FirstChild; nil != child; {
		next := child.NextSibling
		if html.CommentNode == child.Type {
			child.Unlink()
		} else {
			removeDOMComments(child)
		}
		child = next
	}
}

// normalizeNestedTextMarkDOM 将包含子元素的纯样式文本标记还原为语义标签，保留子公式等行内内容。
func normalizeNestedTextMarkDOM(n *html.Node) {
	if n.DataAtom != atom.Span {
		return
	}
	hasElement := false
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode {
			hasElement = true
			break
		}
	}
	if !hasElement {
		return
	}
	types := strings.Fields(util.DomAttrValue(n, "data-type"))
	if len(types) == 0 {
		return
	}
	for _, typ := range types {
		switch typ {
		case "strong", "em", "u", "s", "mark", "sub", "sup":
		default:
			return
		}
	}
	n.Data, n.DataAtom = types[0], atom.Lookup([]byte(types[0]))
	for i, attr := range n.Attr {
		if attr.Key == "data-type" {
			n.Attr = append(n.Attr[:i], n.Attr[i+1:]...)
			break
		}
	}
	for _, typ := range types[1:] {
		wrapper := &html.Node{Type: html.ElementNode, Data: typ, DataAtom: atom.Lookup([]byte(typ))}
		for n.FirstChild != nil {
			child := n.FirstChild
			n.RemoveChild(child)
			wrapper.AppendChild(child)
		}
		n.AppendChild(wrapper)
	}
}

func kaTeXFormula(n *html.Node) (tex string, block bool) {
	classes := strings.Fields(util.DomAttrValue(n, "class"))
	display := slices.Contains(classes, "katex-display")
	if !display && !slices.Contains(classes, "katex") {
		return "", false
	}
	mathML := util.DomChildByTypeAndClass(n, atom.Span, "katex-mathml")
	if nil == mathML {
		return "", false
	}
	for _, math := range util.DomChildrenByType(mathML, atom.Math) {
		for _, annotation := range util.DomChildrenByType(math, atom.Annotation) {
			if "application/x-tex" == util.DomAttrValue(annotation, "encoding") {
				if tex = strings.TrimSpace(util.DomText(annotation)); "" != tex {
					block = display || "block" == util.DomAttrValue(math, "display")
					// 旧剪藏会用单独的段落包裹块级公式，保留该结构的上下文判断。
					if !block && nil != n.Parent && atom.P == n.Parent.DataAtom && nil == n.PrevSibling &&
						(nil == n.NextSibling || html.TextNode == n.NextSibling.Type && "" == strings.TrimSpace(n.NextSibling.Data)) {
						return "", false
					}
					return tex, block
				}
			}
		}
	}
	return "", false
}

func appendInlineMath(tree *parse.Tree, tex string) {
	tex = strings.TrimSpace(tex)
	tex = strings.TrimPrefix(tex, "\\(")
	tex = strings.TrimSuffix(tex, "\\)")
	tex = strings.TrimPrefix(tex, "\\[")
	tex = strings.TrimSuffix(tex, "\\]")
	if "" == tex {
		return
	}

	inlineMath := &ast.Node{Type: ast.NodeInlineMath}
	inlineMath.AppendChild(&ast.Node{Type: ast.NodeInlineMathOpenMarker, Tokens: []byte("$")})
	inlineMath.AppendChild(&ast.Node{Type: ast.NodeInlineMathContent, Tokens: util.StrToBytes(tex)})
	inlineMath.AppendChild(&ast.Node{Type: ast.NodeInlineMathCloseMarker, Tokens: []byte("$")})
	tree.Context.Tip.AppendChild(inlineMath)
	tree.Context.Tip = inlineMath
	defer tree.Context.ParentTip()
}

func appendMathBlock(tree *parse.Tree, tex string) {
	tex = strings.TrimSpace(tex)
	tex = strings.TrimPrefix(tex, "\\(")
	tex = strings.TrimSuffix(tex, "\\)")
	tex = strings.TrimPrefix(tex, "\\[")
	tex = strings.TrimSuffix(tex, "\\]")
	if "" == tex {
		return
	}

	mathBlock := &ast.Node{Type: ast.NodeMathBlock}
	mathBlock.AppendChild(&ast.Node{Type: ast.NodeMathBlockOpenMarker, Tokens: []byte("$$")})
	mathBlock.AppendChild(&ast.Node{Type: ast.NodeMathBlockContent, Tokens: util.StrToBytes(tex)})
	mathBlock.AppendChild(&ast.Node{Type: ast.NodeMathBlockCloseMarker, Tokens: []byte("$$")})

	if ast.NodeParagraph == tree.Context.Tip.Type {
		tree.Context.Tip.InsertAfter(mathBlock)
		if nil == tree.Context.Tip.FirstChild {
			tree.Context.Tip.Unlink()
		}
	} else {
		tree.Context.Tip.AppendChild(mathBlock)
	}
	tree.Context.Tip = mathBlock
	defer tree.Context.ParentTip()
}

func appendSpace(n *html.Node, tree *parse.Tree, lute *Lute) {
	if nil != n.NextSibling {
		if nextText := util.DomText(n.NextSibling); "" != nextText {
			if runes := []rune(nextText); !unicode.IsSpace(runes[0]) {
				if unicode.IsPunct(runes[0]) || unicode.IsSymbol(runes[0]) {
					tree.Context.Tip.InsertBefore(&ast.Node{Type: ast.NodeText, Tokens: []byte(editor.Zwsp)})
					tree.Context.Tip.InsertAfter(&ast.Node{Type: ast.NodeText, Tokens: []byte(editor.Zwsp)})
					return
				}

				if curText := util.DomText(n); "" != curText {
					runes = []rune(curText)
					if lastC := runes[len(runes)-1]; unicode.IsPunct(lastC) || unicode.IsSymbol(lastC) {
						text := tree.Context.Tip.ChildByType(ast.NodeText)
						if nil != text {
							text.Tokens = append([]byte(editor.Zwsp), text.Tokens...)
							text.Tokens = append(text.Tokens, []byte(editor.Zwsp)...)
						}
						return
					}

					spaces := lute.prefixSpaces(curText)
					if "" != spaces {
						previous := tree.Context.Tip.Previous
						if nil != previous {
							if ast.NodeText == previous.Type {
								previous.Tokens = append(previous.Tokens, util.StrToBytes(spaces)...)
							} else {
								previous.InsertAfter(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(spaces)})
							}
						} else {
							tree.Context.Tip.AppendChild(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(spaces)})
						}

						if text := tree.Context.Tip.ChildByType(ast.NodeText); nil != text {
							text.Tokens = bytes.TrimLeft(text.Tokens, " \u0160")
						}
					}
					spaces = lute.suffixSpaces(curText)
					if "" != spaces {
						texts := tree.Context.Tip.ChildrenByType(ast.NodeText)
						if 0 < len(texts) {
							text := texts[len(texts)-1]
							text.Tokens = bytes.TrimRight(text.Tokens, " \u0160")
							if 1 > len(text.Tokens) {
								text.Unlink()
							}
						}
						if nil != n.NextSibling {
							if html.TextNode == n.NextSibling.Type {
								n.NextSibling.Data = spaces + n.NextSibling.Data
							} else {
								tree.Context.Tip.InsertAfter(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(spaces)})
							}
						} else {
							tree.Context.Tip.InsertAfter(&ast.Node{Type: ast.NodeText, Tokens: util.StrToBytes(spaces)})
						}
					}
				}
			}
		}
	}
}
