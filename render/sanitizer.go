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
	"io"
	"strings"
	"unicode"

	"github.com/88250/lute/editor"
	"github.com/88250/lute/html"
	"github.com/88250/lute/util"
)

// 没有实现可扩展的策略，仅过滤不安全的标签和属性。
// 鸣谢 https://github.com/microcosm-cc/bluemonday

var setOfElementsToSkipContent = map[string]interface{}{
	"frame":    nil,
	"frameset": nil,
	//"iframe":   nil,
	"noembed":  nil,
	"noframes": nil,
	"noscript": nil,
	"nostyle":  nil,
	"object":   nil,
	"script":   nil,
	"style":    nil,
	"title":    nil,
}

func Sanitize(str string) string {
	return string(sanitize([]byte(str)))
}

func sanitize(tokens []byte) []byte {
	var (
		buff                     bytes.Buffer
		skipElementContent       bool
		skippingElementsCount    int64
		mostRecentlyStartedToken string
	)

	caretLeftSpace := bytes.Contains(tokens, []byte(" "+editor.Caret))
	tokens = bytes.ReplaceAll(tokens, editor.CaretTokens, []byte(editor.CaretReplacement))

	tokenizer := html.NewTokenizer(bytes.NewReader(tokens))
	for {
		if tokenizer.Next() == html.ErrorToken {
			err := tokenizer.Err()
			if err == io.EOF {
				ret := buff.Bytes()
				if caretLeftSpace {
					ret = bytes.ReplaceAll(ret, []byte("\""+editor.CaretReplacement), []byte("\" "+editor.CaretReplacement))
				} else {
					ret = bytes.ReplaceAll(ret, []byte("\" "+editor.CaretReplacement), []byte("\""+editor.CaretReplacement))
				}
				ret = bytes.ReplaceAll(ret, []byte(editor.CaretReplacement), editor.CaretTokens)
				return ret
			}

			return util.StrToBytes(err.Error())
		}

		token := tokenizer.Token()
		switch token.Type {
		case html.DoctypeToken:
		case html.CommentToken:
		case html.StartTagToken:
			mostRecentlyStartedToken = token.Data

			if _, ok := setOfElementsToSkipContent[token.Data]; ok {
				skipElementContent = true
				skippingElementsCount++
				buff.WriteString(" ")
				break
			}

			if len(token.Attr) != 0 {
				token.Attr = sanitizeAttrs(token.Attr)
			}

			if !skipElementContent {
				// do not escape multiple query parameters
				if linkable(token.Data) {
					writeLinkableBuf(&buff, &token)
				} else {
					buff.WriteString(token.String())
				}
			}
		case html.EndTagToken:
			if mostRecentlyStartedToken == token.Data {
				mostRecentlyStartedToken = ""
			}

			if _, ok := setOfElementsToSkipContent[token.Data]; ok {
				skippingElementsCount--
				if skippingElementsCount == 0 {
					skipElementContent = false
				}
				buff.WriteString(" ")
				break
			}

			if !skipElementContent {
				buff.WriteString(token.String())
			}
		case html.SelfClosingTagToken:
			if len(token.Attr) != 0 {
				token.Attr = sanitizeAttrs(token.Attr)
			}

			if !skipElementContent {
				// do not escape multiple query parameters
				if linkable(token.Data) {
					writeLinkableBuf(&buff, &token)
				} else {
					buff.WriteString(token.String())
				}
			}
		case html.TextToken:
			if !skipElementContent {
				switch mostRecentlyStartedToken {
				case "script":
					// not encouraged, but if a policy allows JavaScript we
					// should not HTML escape it as that would break the output
					buff.WriteString(token.Data)
				case "style":
					// not encouraged, but if a policy allows CSS styles we
					// should not HTML escape it as that would break the output
					buff.WriteString(token.Data)
				default:
					// HTML escape the text
					buff.WriteString(token.String())
				}
			}
		}
	}
}

func linkable(elementName string) bool {
	switch elementName {
	case "a", "area", "blockquote", "img", "link", "script":
		return true
	default:
		return false
	}
}

func writeLinkableBuf(buff *bytes.Buffer, token *html.Token) {
	// do not escape multiple query parameters
	tokenBuff := bytes.NewBufferString("")
	tokenBuff.WriteString("<")
	tokenBuff.WriteString(token.Data)
	for _, attr := range token.Attr {
		if attr.Key == editor.CaretReplacement {
			tokenBuff.WriteString(" " + editor.CaretReplacement)
			continue
		}
		tokenBuff.WriteByte(' ')
		tokenBuff.WriteString(attr.Key)
		tokenBuff.WriteString(`="`)
		switch attr.Key {
		case "href", "src":
			tokenBuff.WriteString(html.EscapeString(attr.Val))
		default:
			// re-apply
			tokenBuff.WriteString(html.EscapeString(attr.Val))
		}
		tokenBuff.WriteByte('"')
	}
	if token.Type == html.SelfClosingTagToken {
		tokenBuff.WriteString(" /")
	}
	tokenBuff.WriteString(">")
	buff.WriteString(tokenBuff.String())
}

// urlAttrs 列出承载 URL 的属性，这些属性都需要做危险协议（javascript: / data:text/html 等）过滤。
// 除了常见的 src/srcset/href 外，还包括 <form action> 和 SVG <a xlink:href>，
// 否则 <form action="javascript:..."> 与 <svg><a xlink:href="javascript:..."> 会绕过过滤。
var urlAttrs = map[string]interface{}{
	"src":        nil,
	"srcset":     nil,
	"href":       nil,
	"action":     nil,
	"xlink:href": nil,
}

func sanitizeAttrs(attrs []*html.Attribute) (ret []*html.Attribute) {
	for _, attr := range attrs {
		if !allowAttr(attr.Key) {
			continue
		}

		if "srcdoc" == attr.Key {
			continue
		}

		if _, ok := urlAttrs[attr.Key]; ok {
			val := strings.ToLower(strings.TrimSpace(attr.Val))
			val = removeSpace(val)
			if strings.HasPrefix(val, "data:image/svg+xml") || strings.HasPrefix(val, "data:text/html") || strings.HasPrefix(val, "javascript") {
				continue
			}

			if newVal := html.UnescapeAttrVal(string(sanitize([]byte(val)))); val != newVal {
				continue
			}
		}

		ret = append(ret, attr)
	}
	return
}

func removeSpace(s string) string {
	rr := make([]rune, 0, len(s))
	for _, r := range s {
		if !unicode.IsSpace(r) || ' ' == r {
			rr = append(rr, r)
		}
	}
	return string(rr)
}

func allowAttr(attrName string) bool {
	if strings.HasPrefix(strings.ToLower(attrName), "on") {
		return false
	}
	for name := range eventAttrs {
		if attrName == name {
			return false
		}
	}
	return true
}

// eventAttrs 包含除事件处理器外的危险属性。
// 事件处理器属性（以 "on" 开头）由 allowAttr 统一拒绝。
var eventAttrs = map[string]interface{}{
	"http-equiv": nil,
	"formaction": nil,
}

// 旧版备注可包含行内 HTML，普通文本中的实体已在保存时转义。
// 仅重建配对的行内格式和链接，其他标记按文本输出。
func inlineMemoHTML(content string) string {
	content = strings.ReplaceAll(content, editor.IALValEscNewLine, " ")
	if !strings.Contains(content, "<") {
		return content
	}
	var out strings.Builder
	var stack []string
	z := html.NewTokenizer(strings.NewReader(content))
	for {
		typ := z.Next()
		if html.ErrorToken == typ {
			if len(stack) != 0 || len(z.Raw()) != 0 {
				return escapeHTMLText(content)
			}
			return out.String()
		}
		raw := string(z.Raw())
		if html.TextToken == typ {
			out.WriteString(escapeHTMLText(raw))
			continue
		}
		token := z.Token()
		switch token.Data {
		case "br":
			if html.StartTagToken == typ || html.SelfClosingTagToken == typ {
				out.WriteString("<br>")
				continue
			}
		case "b", "strong", "i", "em", "u", "s", "del", "sup", "sub", "code", "kbd", "mark", "span", "a":
			switch typ {
			case html.StartTagToken:
				stack = append(stack, token.Data)
				attrs := token.Attr
				token.Attr = nil
				if "a" == token.Data {
					for _, attr := range sanitizeAttrs(attrs) {
						if "href" == attr.Key || "title" == attr.Key {
							token.Attr = append(token.Attr, attr)
						}
					}
				}
				out.WriteString(token.String())
				continue
			case html.EndTagToken:
				if n := len(stack); n > 0 && stack[n-1] == token.Data {
					stack = stack[:n-1]
					out.WriteString(token.String())
					continue
				}
			}
		}
		out.WriteString(escapeHTMLText(raw))
	}
}
