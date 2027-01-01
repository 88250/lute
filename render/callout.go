// Lute - 一款结构化的 Markdown 引擎，支持 Go 和 JavaScript
// Copyright (c) 2019-present, b3log.org
//
// Lute is licensed under Mulan PSL v2.
// You can use this software according to the terms and conditions of the Mulan PSL v2.
// You may obtain a copy of Mulan PSL v2 at:
//         http://license.coscl.org.cn/MulanPSL2
// THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND, EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT, MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
// See the Mulan PSL v2 for more details.

package render

import (
	"strings"

	"github.com/88250/lute/ast"
	"github.com/88250/lute/html"
	"github.com/88250/lute/parse"
)

func calloutTitle(node *ast.Node) string {
	if ast.IsBuiltInCalloutType(node.CalloutType) &&
		(!node.CalloutTitleExplicit && "" == node.CalloutTitle ||
			node.CalloutTitle == ast.GetCalloutTitle(node.CalloutType)) &&
		node.CalloutIcon == ast.GetCalloutIcon(node.CalloutType) {
		return ""
	}

	return strings.TrimSpace(calloutEditableIcon(node) + " " + node.CalloutTitle)
}

func calloutMarker(node *ast.Node) string {
	typ := node.CalloutType
	if source := node.CalloutSource; nil != source && strings.EqualFold(source.Type, typ) {
		typ = source.Type
	}
	return "[!" + typ + "]"
}

// 格式化 Markdown 时只写回源码中的图标和标题。思源 BlockDOM 和 HTML 转换沿用原有的默认值省略规则。
func calloutMarkdown(node *ast.Node) string {
	title := node.CalloutTitle
	if source := node.CalloutSource; nil == source {
		title = calloutTitle(node)
	} else if source.IconExplicit || node.CalloutIcon != ast.GetCalloutIcon(node.CalloutType) {
		title = strings.TrimSpace(calloutEditableIcon(node) + " " + title)
	}
	if "" != title {
		return calloutMarker(node) + " " + title
	}
	return calloutMarker(node)
}

func calloutDisplayTitle(node *ast.Node) string {
	title := node.CalloutTitle
	if "" == title && !node.CalloutTitleExplicit {
		title = ast.GetCalloutTitle(node.CalloutType)
	}
	if "" == title && !node.CalloutTitleExplicit {
		title = node.CalloutType
	}
	return title
}

func calloutEditableIcon(node *ast.Node) string {
	icon := node.CalloutIcon
	if 1 == node.CalloutIconType {
		if ast.IsValidCalloutImageSrc(icon) {
			icon = "![" + ast.CalloutIconImageAlt + "](<" + string(html.EncodeDestination([]byte(icon))) + ">)"
		} else {
			icon = ""
		}
	}
	return icon
}

// 默认值仍可在编辑器中直接修改。标记其来源，避免保存时误删用户手写的同名标题或图标。
func vditorCalloutAttrs(node *ast.Node) [][]string {
	attrs := [][]string{
		{"data-block", "0"},
		{"data-type", "callout"},
		{"data-subtype", html.EscapeHTMLStr(node.CalloutType)},
		{"class", "callout"},
	}
	if !node.CalloutTitleExplicit {
		attrs = append(attrs, []string{"data-callout-default", "title"})
	} else if nil != node.CalloutSource && !node.CalloutSource.IconExplicit && "" != node.CalloutIcon {
		attrs = append(attrs, []string{"data-callout-default", "icon"})
	}
	return attrs
}

func calloutInlineTree(markdown string, options *parse.Options) *parse.Tree {
	tree := parse.Inline("", []byte(markdown), options)
	if nil == tree || nil == tree.Root || nil == tree.Root.FirstChild {
		return tree
	}

	var inlines []*ast.Node
	for child := tree.Root.FirstChild.FirstChild; nil != child; child = child.Next {
		inlines = append(inlines, child)
	}
	tree.Root.FirstChild.Unlink()
	for _, inline := range inlines {
		tree.Root.AppendChild(inline)
	}
	return tree
}

// 标题保留 Markdown 和思源行级标记，未解析为这些节点的原始 HTML 仅作为文本显示。
func (r *BaseRenderer) renderCalloutTitle(node *ast.Node, editable bool) {
	tree := calloutInlineTree(calloutDisplayTitle(node), r.ParseOptions)
	if nil == tree || nil == tree.Root || nil == tree.Root.FirstChild {
		return
	}
	ast.Walk(tree.Root, func(n *ast.Node, entering bool) ast.WalkStatus {
		if entering && ast.NodeInlineHTML == n.Type {
			n.Type = ast.NodeText
		}
		return ast.WalkContinue
	})
	opts := *r.Options
	opts.Sanitize = true
	if editable {
		r.Write(NewProtyleRenderer(tree, &opts, r.ParseOptions).Render())
	} else {
		r.Write(NewHtmlRenderer(tree, &opts, r.ParseOptions).Render())
	}
}
