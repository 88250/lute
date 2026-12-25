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
	"bytes"
	"strings"

	"github.com/88250/lute/ast"
	"github.com/88250/lute/html"
	"github.com/88250/lute/lex"
	"github.com/88250/lute/util"
)

func (r *BaseRenderer) EncodeLinkSpace(dest string) string {
	if r.Options.PreventEncodeLinkSpace {
		return dest
	}

	// Improve export of Markdown hyperlink spaces and markers https://github.com/siyuan-note/siyuan/issues/9792
	return strings.ReplaceAll(dest, " ", "%20")
}

// 引用定义的链接节点跳过了子节点遍历，需要一起写出地址和可选标题。
func (r *BaseRenderer) writeLinkRefDestAndTitle(link *ast.Node) {
	dest := link.ChildByType(ast.NodeLinkDest).Tokens
	if 0 == len(dest) {
		r.WriteString("<>")
	} else {
		r.Write(escapeLinkRefDest(dest))
	}
	if title := link.ChildByType(ast.NodeLinkTitle); nil != title {
		r.writeMarkdownLinkTitle(title)
	}
}

func (r *BaseRenderer) writeMarkdownLinkTitle(title *ast.Node) {
	// 引用定义及由它展开的图片没有单独的空格节点。
	if nil != title.Previous && ast.NodeLinkSpace != title.Previous.Type {
		r.WriteByte(lex.ItemSpace)
	}
	r.WriteByte(lex.ItemDoublequote)
	tokens := title.Tokens
	// 编辑器模式保留了原始转义和实体，普通 Markdown 解析则已经将其解码。
	opts := r.ParseOptions
	if opts.VditorWYSIWYG || opts.VditorIR || opts.VditorSV || opts.ProtyleWYSIWYG {
		r.Write(bytes.ReplaceAll(tokens, []byte("\""), []byte("&quot;")))
	} else {
		if bytes.IndexByte(tokens, lex.ItemBackslash) >= 0 {
			tokens = bytes.ReplaceAll(tokens, []byte("\\"), []byte("\\\\"))
		}
		r.Write(html.EscapeHTML(tokens))
	}
	r.WriteByte(lex.ItemDoublequote)
}

// escapeLinkRefDest 转义 Markdown 地址中不成对的圆括号，保留已配对和已转义的圆括号。
func escapeLinkRefDest(dest []byte) []byte {
	var unmatched []int // 不成对的圆括号位置，按升序排列
	for i, token := range dest {
		if (lex.ItemOpenParen != token && lex.ItemCloseParen != token) || lex.IsBackslashEscapePunct(dest, i) {
			continue
		}
		if last := len(unmatched) - 1; lex.ItemCloseParen == token && 0 <= last && lex.ItemOpenParen == dest[unmatched[last]] {
			unmatched = unmatched[:last]
			continue
		}
		unmatched = append(unmatched, i)
	}
	if 1 > len(unmatched) {
		return dest
	}

	ret := make([]byte, 0, len(dest)+len(unmatched))
	start := 0
	for _, i := range unmatched {
		ret = append(ret, dest[start:i]...)
		ret = append(ret, lex.ItemBackslash)
		start = i
	}
	return append(ret, dest[start:]...)
}

func (r *BaseRenderer) LinkPath(dest []byte) []byte {
	dest = r.RelativePath(dest)
	dest = r.PrefixPath(dest)
	return dest
}

func (r *BaseRenderer) PrefixPath(dest []byte) []byte {
	if "" == r.Options.LinkPrefix {
		return dest
	}

	linkPrefix := util.StrToBytes(r.Options.LinkPrefix)
	ret := append(linkPrefix, dest...)
	return ret
}

func (r *BaseRenderer) RelativePath(dest []byte) []byte {
	if "" == r.Options.LinkBase {
		return dest
	}

	if !r.isRelativePath(dest) {
		return dest
	}

	if !bytes.HasPrefix(dest, []byte("assets/")) &&
		(strings.HasPrefix(r.Options.LinkBase, "https://assets.b3logfile.com/siyuan/") || strings.HasPrefix(r.Options.LinkBase, "https://assets.liuyun.io/siyuan/")) {
		return dest
	}

	dest = bytes.ReplaceAll(dest, []byte("%5C"), []byte("\\"))
	linkBase := util.StrToBytes(r.Options.LinkBase)
	if !bytes.HasSuffix(linkBase, []byte("/")) {
		linkBase = append(linkBase, []byte("/")...)
	}
	ret := append(linkBase, dest...)
	if bytes.Equal(linkBase, ret) {
		return []byte("")
	}
	return ret
}

func (r *BaseRenderer) isRelativePath(dest []byte) bool {
	if 1 > len(dest) {
		return true
	}

	if '/' == dest[0] {
		return false
	}

	// 检查特定协议前缀
	lowerDest := strings.ToLower(string(dest))
	if strings.HasPrefix(lowerDest, "data:") ||
		strings.HasPrefix(lowerDest, "mailto:") ||
		strings.HasPrefix(lowerDest, "tel:") ||
		strings.HasPrefix(lowerDest, "sms:") {
		return false
	}
	return !bytes.Contains(dest, []byte(":/")) && !bytes.Contains(dest, []byte(":\\")) && !bytes.Contains(dest, []byte(":%5C"))
}
