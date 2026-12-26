// Lute - 一款结构化的 Markdown 引擎，支持 Go 和 JavaScript
// Copyright (c) 2019-present, b3log.org
//
// Lute is licensed under Mulan PSL v2.
// You can use this software according to the terms and conditions of the Mulan PSL v2.
// You may obtain a copy of Mulan PSL v2 at:
//         http://license.coscl.org.cn/MulanPSL2
// THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND, EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT, MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
// See the Mulan PSL v2 for more details.

package parse

import (
	"bytes"
	"strings"

	"github.com/88250/lute/ast"
	"github.com/88250/lute/lex"
)

// CalloutStart 判断提示块（> [!Note]）是否开始。
func CalloutStart(t *Tree, container *ast.Node) int {
	if !t.Context.ParseOption.Callout {
		return 0
	}

	if t.Context.indented {
		return 0
	}

	marker := lex.Peek(t.Context.currentLine, t.Context.nextNonspace)
	if lex.ItemGreater != marker {
		return 0
	}

	t.Context.advanceNextNonspace()
	t.Context.advanceOffset(1, false)

	content := string(bytes.TrimSpace(t.Context.currentLine[t.Context.offset:]))
	if !strings.HasPrefix(content, "[!") {
		return 0
	}

	idx := strings.Index(content, "]")
	if 0 > idx {
		return 0
	}

	t.Context.closeUnmatchedBlocks()
	t.Context.addChild(ast.NodeCallout)
	return 1
}

func CalloutContinue(callout *ast.Node, context *Context) int {
	ln := context.currentLine
	if !context.indented && lex.Peek(ln, context.nextNonspace) == lex.ItemGreater {
		context.advanceNextNonspace()
		context.advanceOffset(1, false)
		if token := lex.Peek(ln, context.offset); lex.ItemSpace == token || lex.ItemTab == token {
			context.advanceOffset(1, true)
		}
		return 0
	}
	return 1
}

// isCalloutTitleOnly 判断 tokens 是否仅包含提示块声明，引述中的链接和图片不是提示块声明。
func isCalloutTitleOnly(tokens []byte) bool {
	content := bytes.TrimSpace(tokens)
	end := bytes.IndexByte(content, ']')
	return !bytes.Contains(content, []byte("\n")) && 3 <= end && bytes.HasPrefix(content, []byte("[!")) &&
		!bytes.ContainsRune(content[2:end], '[') && !bytes.HasPrefix(content[end+1:], []byte("("))
}

func (context *Context) calloutFinalize(callout *ast.Node) {
	p := callout.FirstChild
	lines := bytes.Split(p.Tokens, []byte("\n"))
	content := bytes.TrimSpace(lines[0])
	end := bytes.IndexByte(content, ']')
	// 带属性的空段落仍是正文，保留其 ID 和属性。
	titleOnly := 1 == len(lines) && nil == p.Next && 0 == len(p.KramdownIAL)
	setextTitle := ast.NodeHeading == p.Type && p.HeadingSetext && 1 == len(lines)
	if 3 > end || !bytes.HasPrefix(content, []byte("[!")) ||
		(titleOnly || setextTitle) && (bytes.ContainsRune(content[2:end], '[') || end+1 < len(content) && '(' == content[end+1]) {
		// 引述中的链接和图片不能作为单行提示块，也不能作为 Setext 标题的提示块声明。
		callout.Type = ast.NodeBlockquote
		callout.PrependChild(&ast.Node{Type: ast.NodeBlockquoteMarker})
		return
	}

	typ := string(bytes.TrimSpace(content[2:end]))
	context.ParseCalloutInfo(callout, typ, string(bytes.TrimSpace(content[end+1:])), titleOnly)
	if titleOnly {
		// 单行提示块的首行只包含标题，不生成正文段落。
		p.Unlink()
		return
	}
	p.Tokens = bytes.Join(lines[1:], []byte("\n"))
	// 行级解析会清理 Tokens 为 nil 的段落，已有属性时保留空切片。
	if 0 == len(p.Tokens) && 0 == len(p.KramdownIAL) {
		p.Tokens = nil
	}
}

// ParseCalloutInfo 解析提示块首行，供 Markdown 和 Vditor 编辑后的标题共用。
func (context *Context) ParseCalloutInfo(callout *ast.Node, typ, title string, titleOnly bool) {
	callout.CalloutSource = &ast.CalloutSource{Type: typ}
	if upper := strings.ToUpper(typ); titleOnly && ast.IsBuiltInCalloutType(upper) {
		typ = upper
	}
	callout.CalloutType = typ
	callout.CalloutTitleExplicit = "" != title
	if icon, remains, ok := context.parseCalloutImageIcon(title); ok {
		callout.CalloutIcon = icon
		callout.CalloutIconType = 1
		title = remains
	}
	icon := strings.Split(title, " ")[0]
	if "" == callout.CalloutIcon && "" != icon {
		if IsEmoji(icon) {
			callout.CalloutIcon = icon
			title = strings.TrimSpace(title[len(icon):])
		} else {
			emoji := EmojiAliasUnicode[strings.ReplaceAll(icon, ":", "")]
			if "" != emoji {
				callout.CalloutIcon = emoji
				title = strings.TrimSpace(title[len(icon):])
				if strings.HasPrefix(emoji, "/emojis/") {
					callout.CalloutIconType = 1
				}
			}
		}
	}

	callout.CalloutSource.IconExplicit = "" != callout.CalloutIcon
	if "" == callout.CalloutIcon && ast.IsBuiltInCalloutType(typ) {
		callout.CalloutIcon = ast.GetCalloutIcon(typ)
	}

	callout.CalloutTitle = title
}

func (context *Context) parseCalloutImageIcon(title string) (icon, remains string, ok bool) {
	marker := "![" + ast.CalloutIconImageAlt + "]"
	if !strings.HasPrefix(title, marker) {
		return
	}

	passed, rest, destination := context.parseInlineLinkDest([]byte(title[len(marker):]))
	if nil == passed || !ast.IsValidCalloutImageSrc(string(destination)) {
		return "", "", false
	}
	if 0 < len(rest) && lex.ItemCloseParen == rest[0] {
		rest = rest[1:]
	}
	if 0 < len(rest) && !lex.IsWhitespace(rest[0]) {
		return "", "", false
	}
	return string(destination), strings.TrimSpace(string(rest)), true
}
