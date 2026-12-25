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
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/88250/lute/ast"
	"github.com/88250/lute/editor"
	"github.com/88250/lute/html"
	"github.com/88250/lute/lex"
	"github.com/88250/lute/parse"
	"github.com/88250/lute/util"
)

// FormatRenderer 描述了格式化渲染器。
type FormatRenderer struct {
	*BaseRenderer
	NodeWriterStack        []*bytes.Buffer // 节点输出缓冲栈
	tabsFenceLengths       map[*ast.Node]int
	PreserveTextCodeFences bool // 保留普通文本中的围栏字符，编辑输入转换时不启用
}

// NewFormatRenderer 创建一个格式化渲染器。
func NewFormatRenderer(tree *parse.Tree, options *Options, parseOptions *parse.Options) *FormatRenderer {
	ret := &FormatRenderer{BaseRenderer: NewBaseRenderer(tree, options, parseOptions)}
	ret.RendererFuncs[ast.NodeDocument] = ret.renderDocument
	ret.RendererFuncs[ast.NodeParagraph] = ret.renderParagraph
	ret.RendererFuncs[ast.NodeText] = ret.renderText
	ret.RendererFuncs[ast.NodeCodeSpan] = ret.renderCodeSpan
	ret.RendererFuncs[ast.NodeCodeSpanOpenMarker] = ret.renderCodeSpanOpenMarker
	ret.RendererFuncs[ast.NodeCodeSpanContent] = ret.renderCodeSpanContent
	ret.RendererFuncs[ast.NodeCodeSpanCloseMarker] = ret.renderCodeSpanCloseMarker
	ret.RendererFuncs[ast.NodeCodeBlock] = ret.renderCodeBlock
	ret.RendererFuncs[ast.NodeCodeBlockFenceOpenMarker] = ret.renderCodeBlockOpenMarker
	ret.RendererFuncs[ast.NodeCodeBlockFenceInfoMarker] = ret.renderCodeBlockInfoMarker
	ret.RendererFuncs[ast.NodeCodeBlockCode] = ret.renderCodeBlockCode
	ret.RendererFuncs[ast.NodeCodeBlockFenceCloseMarker] = ret.renderCodeBlockCloseMarker
	ret.RendererFuncs[ast.NodeMathBlock] = ret.renderMathBlock
	ret.RendererFuncs[ast.NodeMathBlockOpenMarker] = ret.renderMathBlockOpenMarker
	ret.RendererFuncs[ast.NodeMathBlockContent] = ret.renderMathBlockContent
	ret.RendererFuncs[ast.NodeMathBlockCloseMarker] = ret.renderMathBlockCloseMarker
	ret.RendererFuncs[ast.NodeInlineMath] = ret.renderInlineMath
	ret.RendererFuncs[ast.NodeInlineMathOpenMarker] = ret.renderInlineMathOpenMarker
	ret.RendererFuncs[ast.NodeInlineMathContent] = ret.renderInlineMathContent
	ret.RendererFuncs[ast.NodeInlineMathCloseMarker] = ret.renderInlineMathCloseMarker
	ret.RendererFuncs[ast.NodeEmphasis] = ret.renderEmphasis
	ret.RendererFuncs[ast.NodeEmA6kOpenMarker] = ret.renderEmAsteriskOpenMarker
	ret.RendererFuncs[ast.NodeEmA6kCloseMarker] = ret.renderEmAsteriskCloseMarker
	ret.RendererFuncs[ast.NodeEmU8eOpenMarker] = ret.renderEmUnderscoreOpenMarker
	ret.RendererFuncs[ast.NodeEmU8eCloseMarker] = ret.renderEmUnderscoreCloseMarker
	ret.RendererFuncs[ast.NodeStrong] = ret.renderStrong
	ret.RendererFuncs[ast.NodeStrongA6kOpenMarker] = ret.renderStrongA6kOpenMarker
	ret.RendererFuncs[ast.NodeStrongA6kCloseMarker] = ret.renderStrongA6kCloseMarker
	ret.RendererFuncs[ast.NodeStrongU8eOpenMarker] = ret.renderStrongU8eOpenMarker
	ret.RendererFuncs[ast.NodeStrongU8eCloseMarker] = ret.renderStrongU8eCloseMarker
	ret.RendererFuncs[ast.NodeBlockquote] = ret.renderBlockquote
	ret.RendererFuncs[ast.NodeBlockquoteMarker] = ret.renderBlockquoteMarker
	ret.RendererFuncs[ast.NodeHeading] = ret.renderHeading
	ret.RendererFuncs[ast.NodeHeadingC8hMarker] = ret.renderHeadingC8hMarker
	ret.RendererFuncs[ast.NodeHeadingID] = ret.renderHeadingID
	ret.RendererFuncs[ast.NodeList] = ret.renderList
	ret.RendererFuncs[ast.NodeListItem] = ret.renderListItem
	ret.RendererFuncs[ast.NodeMindmap] = ret.renderList
	ret.RendererFuncs[ast.NodeMindmapItem] = ret.renderListItem
	ret.RendererFuncs[ast.NodeThematicBreak] = ret.renderThematicBreak
	ret.RendererFuncs[ast.NodeHardBreak] = ret.renderHardBreak
	ret.RendererFuncs[ast.NodeSoftBreak] = ret.renderSoftBreak
	ret.RendererFuncs[ast.NodeHTMLBlock] = ret.renderHTML
	ret.RendererFuncs[ast.NodeInlineHTML] = ret.renderInlineHTML
	ret.RendererFuncs[ast.NodeLink] = ret.renderLink
	ret.RendererFuncs[ast.NodeImage] = ret.renderImage
	ret.RendererFuncs[ast.NodeBang] = ret.renderBang
	ret.RendererFuncs[ast.NodeOpenBracket] = ret.renderOpenBracket
	ret.RendererFuncs[ast.NodeCloseBracket] = ret.renderCloseBracket
	ret.RendererFuncs[ast.NodeOpenParen] = ret.renderOpenParen
	ret.RendererFuncs[ast.NodeCloseParen] = ret.renderCloseParen
	ret.RendererFuncs[ast.NodeLess] = ret.renderLess
	ret.RendererFuncs[ast.NodeGreater] = ret.renderGreater
	ret.RendererFuncs[ast.NodeOpenBrace] = ret.renderOpenBrace
	ret.RendererFuncs[ast.NodeCloseBrace] = ret.renderCloseBrace
	ret.RendererFuncs[ast.NodeLinkText] = ret.renderLinkText
	ret.RendererFuncs[ast.NodeLinkSpace] = ret.renderLinkSpace
	ret.RendererFuncs[ast.NodeLinkDest] = ret.renderLinkDest
	ret.RendererFuncs[ast.NodeLinkTitle] = ret.renderLinkTitle
	ret.RendererFuncs[ast.NodeStrikethrough] = ret.renderStrikethrough
	ret.RendererFuncs[ast.NodeStrikethrough1OpenMarker] = ret.renderStrikethrough1OpenMarker
	ret.RendererFuncs[ast.NodeStrikethrough1CloseMarker] = ret.renderStrikethrough1CloseMarker
	ret.RendererFuncs[ast.NodeStrikethrough2OpenMarker] = ret.renderStrikethrough2OpenMarker
	ret.RendererFuncs[ast.NodeStrikethrough2CloseMarker] = ret.renderStrikethrough2CloseMarker
	ret.RendererFuncs[ast.NodeTaskListItemMarker] = ret.renderTaskListItemMarker
	ret.RendererFuncs[ast.NodeTable] = ret.renderTable
	ret.RendererFuncs[ast.NodeTableHead] = ret.renderTableHead
	ret.RendererFuncs[ast.NodeTableRow] = ret.renderTableRow
	ret.RendererFuncs[ast.NodeTableCell] = ret.renderTableCell
	ret.RendererFuncs[ast.NodeEmoji] = ret.renderEmoji
	ret.RendererFuncs[ast.NodeEmojiUnicode] = ret.renderEmojiUnicode
	ret.RendererFuncs[ast.NodeEmojiImg] = ret.renderEmojiImg
	ret.RendererFuncs[ast.NodeEmojiAlias] = ret.renderEmojiAlias
	ret.RendererFuncs[ast.NodeFootnotesDefBlock] = ret.renderFootnotesDefBlock
	ret.RendererFuncs[ast.NodeFootnotesDef] = ret.renderFootnotesDef
	ret.RendererFuncs[ast.NodeFootnotesRef] = ret.renderFootnotesRef
	ret.RendererFuncs[ast.NodeToC] = ret.renderToC
	ret.RendererFuncs[ast.NodeBackslash] = ret.renderBackslash
	ret.RendererFuncs[ast.NodeBackslashContent] = ret.renderBackslashContent
	ret.RendererFuncs[ast.NodeHTMLEntity] = ret.renderHtmlEntity
	ret.RendererFuncs[ast.NodeYamlFrontMatter] = ret.renderYamlFrontMatter
	ret.RendererFuncs[ast.NodeYamlFrontMatterOpenMarker] = ret.renderYamlFrontMatterOpenMarker
	ret.RendererFuncs[ast.NodeYamlFrontMatterContent] = ret.renderYamlFrontMatterContent
	ret.RendererFuncs[ast.NodeYamlFrontMatterCloseMarker] = ret.renderYamlFrontMatterCloseMarker
	ret.RendererFuncs[ast.NodeBlockRef] = ret.renderBlockRef
	ret.RendererFuncs[ast.NodeBlockRefID] = ret.renderBlockRefID
	ret.RendererFuncs[ast.NodeBlockRefSpace] = ret.renderBlockRefSpace
	ret.RendererFuncs[ast.NodeBlockRefText] = ret.renderBlockRefText
	ret.RendererFuncs[ast.NodeBlockRefDynamicText] = ret.renderBlockRefDynamicText
	ret.RendererFuncs[ast.NodeFileAnnotationRef] = ret.renderFileAnnotationRef
	ret.RendererFuncs[ast.NodeFileAnnotationRefID] = ret.renderFileAnnotationRefID
	ret.RendererFuncs[ast.NodeFileAnnotationRefSpace] = ret.renderFileAnnotationRefSpace
	ret.RendererFuncs[ast.NodeFileAnnotationRefText] = ret.renderFileAnnotationRefText
	ret.RendererFuncs[ast.NodeMark] = ret.renderMark
	ret.RendererFuncs[ast.NodeMark1OpenMarker] = ret.renderMark1OpenMarker
	ret.RendererFuncs[ast.NodeMark1CloseMarker] = ret.renderMark1CloseMarker
	ret.RendererFuncs[ast.NodeMark2OpenMarker] = ret.renderMark2OpenMarker
	ret.RendererFuncs[ast.NodeMark2CloseMarker] = ret.renderMark2CloseMarker
	ret.RendererFuncs[ast.NodeSup] = ret.renderSup
	ret.RendererFuncs[ast.NodeSupOpenMarker] = ret.renderSupOpenMarker
	ret.RendererFuncs[ast.NodeSupCloseMarker] = ret.renderSupCloseMarker
	ret.RendererFuncs[ast.NodeSub] = ret.renderSub
	ret.RendererFuncs[ast.NodeSubOpenMarker] = ret.renderSubOpenMarker
	ret.RendererFuncs[ast.NodeSubCloseMarker] = ret.renderSubCloseMarker
	ret.RendererFuncs[ast.NodeKramdownBlockIAL] = ret.renderKramdownBlockIAL
	ret.RendererFuncs[ast.NodeKramdownSpanIAL] = ret.renderKramdownSpanIAL
	ret.RendererFuncs[ast.NodeBlockQueryEmbed] = ret.renderBlockQueryEmbed
	ret.RendererFuncs[ast.NodeBlockQueryEmbedScript] = ret.renderBlockQueryEmbedScript
	ret.RendererFuncs[ast.NodeTag] = ret.renderTag
	ret.RendererFuncs[ast.NodeTagOpenMarker] = ret.renderTagOpenMarker
	ret.RendererFuncs[ast.NodeTagCloseMarker] = ret.renderTagCloseMarker
	ret.RendererFuncs[ast.NodeLinkRefDefBlock] = ret.renderLinkRefDefBlock
	ret.RendererFuncs[ast.NodeLinkRefDef] = ret.renderLinkRefDef
	ret.RendererFuncs[ast.NodeSuperBlock] = ret.renderSuperBlock
	ret.RendererFuncs[ast.NodeSuperBlockOpenMarker] = ret.renderSuperBlockOpenMarker
	ret.RendererFuncs[ast.NodeSuperBlockLayoutMarker] = ret.renderSuperBlockLayoutMarker
	ret.RendererFuncs[ast.NodeSuperBlockCloseMarker] = ret.renderSuperBlockCloseMarker
	ret.RendererFuncs[ast.NodeGitConflict] = ret.renderGitConflict
	ret.RendererFuncs[ast.NodeGitConflictOpenMarker] = ret.renderGitConflictOpenMarker
	ret.RendererFuncs[ast.NodeGitConflictContent] = ret.renderGitConflictContent
	ret.RendererFuncs[ast.NodeGitConflictCloseMarker] = ret.renderGitConflictCloseMarker
	ret.RendererFuncs[ast.NodeIFrame] = ret.renderIFrame
	ret.RendererFuncs[ast.NodeWidget] = ret.renderWidget
	ret.RendererFuncs[ast.NodeVideo] = ret.renderVideo
	ret.RendererFuncs[ast.NodeAudio] = ret.renderAudio
	ret.RendererFuncs[ast.NodeKbd] = ret.renderKbd
	ret.RendererFuncs[ast.NodeKbdOpenMarker] = ret.renderKbdOpenMarker
	ret.RendererFuncs[ast.NodeKbdCloseMarker] = ret.renderKbdCloseMarker
	ret.RendererFuncs[ast.NodeUnderline] = ret.renderUnderline
	ret.RendererFuncs[ast.NodeUnderlineOpenMarker] = ret.renderUnderlineOpenMarker
	ret.RendererFuncs[ast.NodeUnderlineCloseMarker] = ret.renderUnderlineCloseMarker
	ret.RendererFuncs[ast.NodeBr] = ret.renderBr
	ret.RendererFuncs[ast.NodeTextMark] = ret.renderTextMark
	ret.RendererFuncs[ast.NodeAttributeView] = ret.renderAttributeView
	ret.RendererFuncs[ast.NodeCustomBlock] = ret.renderCustomBlock
	ret.RendererFuncs[ast.NodeHTMLTag] = ret.renderHTMLTag
	ret.RendererFuncs[ast.NodeHTMLTagOpen] = ret.renderHTMLTagOpen
	ret.RendererFuncs[ast.NodeHTMLTagClose] = ret.renderHTMLTagClose
	ret.RendererFuncs[ast.NodeCallout] = ret.renderCallout
	ret.RendererFuncs[ast.NodeTabs] = ret.renderTabs
	ret.RendererFuncs[ast.NodeTabItem] = ret.renderTabs
	return ret
}

func (r *FormatRenderer) renderCallout(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.renderBlockquote(node, entering)
		r.WriteString(calloutMarkdown(node))
		r.Newline()
	} else {
		r.renderBlockquote(node, entering)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHTMLTag(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHTMLTagOpen(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHTMLTagClose(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCustomBlock(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		r.WriteString(";;;")
		r.WriteString(node.CustomBlockInfo)
		r.Newline()
		r.Write(node.Tokens)
		r.Newline()
		r.WriteString(";;;")
		if !r.isLastNode(r.Tree.Root, node) {
			if r.withoutKramdownBlockIAL(node) {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderAttributeView(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		r.Tag("div", [][]string{
			{"data-type", "NodeAttributeView"},
			{"data-av-id", node.AttributeViewID},
			{"data-av-type", node.AttributeViewType},
		}, false)
		r.WriteString("</div>")
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			if r.withoutKramdownBlockIAL(node) {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTextMark(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if parse.ContainTextMark(node, "code", "inline-math", "kbd") {
			if r.Options.AutoSpace {
				if text := node.PreviousNodeText(); "" != text {
					lastc, _ := utf8.DecodeLastRuneInString(text)
					if editor.Zwsp == string(lastc) {
						text = strings.TrimSuffix(text, editor.Zwsp)
						lastc, _ = utf8.DecodeLastRuneInString(text)
					}
					if unicode.IsLetter(lastc) || unicode.IsDigit(lastc) {
						r.WriteByte(lex.ItemSpace)
					}
				}
			}
		} else {
			r.TextAutoSpacePrevious(node)
		}

		attrs := r.renderTextMarkAttrs(node)
		r.Tag("span", attrs, false)
		textContent := node.TextMarkTextContent
		if node.ParentIs(ast.NodeTableCell) {
			textContent = strings.ReplaceAll(textContent, "\\|", "|")
			if !node.IsTextMarkType("code") {
				textContent = strings.ReplaceAll(textContent, "|", "\\|")
			} else {
				textContent = strings.ReplaceAll(textContent, "|", "&#124;")
			}
			textContent = strings.ReplaceAll(textContent, "\n", "<br/>")
			if strings.Contains(node.TextMarkType, "code") {
				textContent = strings.ReplaceAll(textContent, "<br/>", "")
			}
		}

		if r.Options.AutoSpace && !parse.ContainTextMark(node, "block-ref", "pre-block-ref", "code", "inline-math", "kbd", "tag") {
			// `优化排版` 支持行级元素加粗、斜体等 https://github.com/siyuan-note/siyuan/issues/6800
			textContent = string(r.Space([]byte(textContent)))
		}

		r.WriteString(textContent)
	} else {
		r.WriteString("</span>")
		if parse.ContainTextMark(node, "code", "inline-math", "kbd") {
			if r.Options.AutoSpace {
				if text := node.NextNodeText(); "" != text {
					firstc, _ := utf8.DecodeRuneInString(text)
					if editor.Zwsp == string(firstc) {
						text = strings.TrimPrefix(text, editor.Zwsp)
						firstc, _ = utf8.DecodeRuneInString(text)
					}
					if unicode.IsLetter(firstc) || unicode.IsDigit(firstc) {
						r.WriteByte(lex.ItemSpace)
					}
				}
			}
		} else {
			r.TextAutoSpaceNext(node)
		}
	}
	return ast.WalkContinue
}

// 仅编辑器和内部 Markdown 保留预引用条件。表格中的竖线不得拆开单元格。
func preBlockRefAttrs(node *ast.Node) (attrs [][]string) {
	target := html.EscapeHTMLStr(node.TextMarkPreBlockRefTarget)
	if node.ParentIs(ast.NodeTableCell) {
		target = strings.ReplaceAll(target, "|", "&#124;")
	}
	attrs = [][]string{{"data-notebook", html.EscapeHTMLStr(node.TextMarkPreBlockRefBox)}, {"data-target", target},
		{"data-subtype", html.EscapeHTMLStr(node.TextMarkBlockRefSubtype)}}
	if node.TextMarkPreBlockRefKind != "" {
		attrs = append(attrs, []string{"data-kind", html.EscapeHTMLStr(node.TextMarkPreBlockRefKind)})
	}
	return
}

func (r *FormatRenderer) renderTextMarkAttrs(node *ast.Node) (attrs [][]string) {
	attrs = [][]string{{"data-type", node.TextMarkType}}
	if "" != node.TextMarkFlashcardOcclusionID {
		attrs = append(attrs, []string{"data-occlusion-id", node.TextMarkFlashcardOcclusionID})
	}

	types := strings.Split(node.TextMarkType, " ")
	for _, typ := range types {
		if "pre-block-ref" == typ {
			attrs = append(attrs, preBlockRefAttrs(node)...)
		} else if "block-ref" == typ {
			attrs = append(attrs, []string{"data-subtype", node.TextMarkBlockRefSubtype})
			attrs = append(attrs, []string{"data-id", node.TextMarkBlockRefID})
		} else if "a" == typ {
			href := node.TextMarkAHref
			href = string(r.LinkPath([]byte(href)))

			if node.ParentIs(ast.NodeTableCell) {
				href = strings.ReplaceAll(href, "\\|", "|")
				href = strings.ReplaceAll(href, "|", "\\|")
			}

			attrs = append(attrs, []string{"data-href", href})
			if "" != node.TextMarkATitle {
				title := node.TextMarkATitle
				if node.ParentIs(ast.NodeTableCell) {
					title = strings.ReplaceAll(title, "\\|", "|")
					title = strings.ReplaceAll(title, "|", "\\|")
				}
				attrs = append(attrs, []string{"data-title", title})
			}
		} else if "inline-math" == typ {
			attrs = append(attrs, []string{"data-subtype", "math"})
			inlineMathContent := node.TextMarkInlineMathContent
			if node.ParentIs(ast.NodeTableCell) {
				// Improve the handling of inline-math containing `|` in the table https://github.com/siyuan-note/siyuan/issues/9227
				inlineMathContent = strings.ReplaceAll(inlineMathContent, "|", "&#124;")
				inlineMathContent = strings.ReplaceAll(inlineMathContent, "\n", "<br/>")
			}
			inlineMathContent = html.EscapeHTMLStr(inlineMathContent)
			attrs = append(attrs, []string{"data-content", inlineMathContent})
			attrs = append(attrs, []string{"contenteditable", "false"})
			attrs = append(attrs, []string{"class", "render-node"})
		} else if "file-annotation-ref" == typ {
			attrs = append(attrs, []string{"data-id", html.EscapeHTMLStr(node.TextMarkFileAnnotationRefID)})
		} else if "inline-memo" == typ {
			inlineMemoContent := node.TextMarkInlineMemoContent
			attrs = append(attrs, []string{"data-inline-memo-content", html.EscapeHTMLStr(inlineMemoContent)})
		}
	}
	return
}

func (r *FormatRenderer) renderBr(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if node.ParentIs(ast.NodeTableCell) {
			r.WriteString("<br />")
		} else {
			r.WriteByte(lex.ItemNewline)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderUnderline(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderUnderlineOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("<u>")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderUnderlineCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("</u>")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderKbd(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderKbdOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("<kbd>")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderKbdCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("</kbd>")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderVideo(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		tokens := node.Tokens
		tokens = r.tagSrcPath(tokens)
		r.Write(tokens)
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			r.WriteByte(lex.ItemNewline)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderAudio(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		tokens := node.Tokens
		tokens = r.tagSrcPath(tokens)
		r.Write(tokens)
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			r.WriteByte(lex.ItemNewline)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderIFrame(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		tokens := node.Tokens
		tokens = r.tagSrcPath(tokens)
		r.Write(tokens)
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			r.WriteByte(lex.ItemNewline)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderWidget(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		tokens := node.Tokens
		tokens = r.tagSrcPath(tokens)
		r.Write(tokens)
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			r.WriteByte(lex.ItemNewline)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderGitConflictCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderGitConflictContent(node *ast.Node, entering bool) ast.WalkStatus {
	if !entering {
		r.Write(node.Tokens)
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderGitConflictOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderGitConflict(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSuperBlock(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSuperBlockOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering && r.Options.SuperBlock {
		r.Write([]byte("{{{"))
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSuperBlockLayoutMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering && r.Options.SuperBlock {
		r.Write(node.Tokens)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSuperBlockCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if r.Options.SuperBlock {
			r.Newline()
			r.Write([]byte("}}}"))
			r.Newline()
		}
		if !r.isLastNode(r.Tree.Root, node) {
			if r.withoutKramdownBlockIAL(node.Parent) {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLinkRefDefBlock(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLinkRefDef(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemOpenBracket)
		r.Write(node.Tokens)
		r.WriteString("]: ")
	} else {
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTag(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.TextAutoSpacePrevious(node)
	} else {
		r.TextAutoSpaceNext(node)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTagOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemCrosshatch)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTagCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemCrosshatch)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderKramdownBlockIAL(node *ast.Node, entering bool) ast.WalkStatus {
	if !r.Options.KramdownBlockIAL {
		return ast.WalkContinue
	}

	if nil != node.Previous && (ast.NodeListItem == node.Previous.Type || ast.NodeMindmapItem == node.Previous.Type || ast.NodeTabItem == node.Previous.Type) {
		return ast.WalkContinue
	}
	if entering {
		r.Newline()
		if r.Options.KramdownBlockIAL {
			if util.IsDocIAL(node.Tokens) {
				r.WriteByte(lex.ItemNewline)
			}
			r.Write(node.Tokens)
		}
	} else {
		if ast.NodeListItem == node.Parent.Type || ast.NodeMindmapItem == node.Parent.Type || ast.NodeList == node.Parent.Type || ast.NodeMindmap == node.Parent.Type {
			if !node.Parent.ListData.Tight {
				r.Newline()
			}
		} else {
			r.Newline()
		}
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderKramdownSpanIAL(node *ast.Node, entering bool) ast.WalkStatus {
	if !r.Options.KramdownSpanIAL {
		return ast.WalkContinue
	}
	if isTableCellIALNode(node) {
		return ast.WalkContinue
	}

	if entering {
		r.Write(node.Tokens)
	} else {
		if previous := node.Previous; nil != previous && parse.ContainTextMark(previous, "code", "inline-math", "kbd") && r.Options.AutoSpace {
			if text := node.NextNodeText(); "" != text {
				firstc, _ := utf8.DecodeRuneInString(text)
				if editor.Zwsp == string(firstc) {
					text = strings.TrimPrefix(text, editor.Zwsp)
					firstc, _ = utf8.DecodeRuneInString(text)
				}
				if unicode.IsLetter(firstc) || unicode.IsDigit(firstc) {
					r.WriteByte(lex.ItemSpace)
				}
			}
		}
	}
	return ast.WalkContinue
}

func isTableCellIALNode(node *ast.Node) bool {
	if nil != node.Parent && ast.NodeTableCell == node.Parent.Type && node == node.Parent.FirstChild && 0 < len(node.Parent.KramdownIAL) {
		return true
	}
	return nil != node.Previous && ast.NodeTableCell == node.Previous.Type && 0 < len(node.Previous.KramdownIAL) &&
		bytes.Equal(node.Tokens, parse.IAL2Tokens(node.Previous.KramdownIAL))
}

func (r *FormatRenderer) renderMark(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.TextAutoSpacePrevious(node)
	} else {
		r.TextAutoSpaceNext(node)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMark1OpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("=")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMark1CloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("=")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMark2OpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("==")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMark2CloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("==")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSup(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSupOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("^")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSupCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("^")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSub(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSubOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("~")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSubCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("~")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockQueryEmbedScript(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockQueryEmbed(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
	} else {
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockRef(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockRefID(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockRefSpace(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemSpace)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockRefText(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemDoublequote)
		tokens := html.EscapeHTML(node.Tokens)
		tokens = bytes.ReplaceAll(tokens, []byte("'"), []byte("&apos;"))
		r.Write(tokens)
		r.WriteByte(lex.ItemDoublequote)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockRefDynamicText(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemSinglequote)
		tokens := html.EscapeHTML(node.Tokens)
		tokens = bytes.ReplaceAll(tokens, []byte("'"), []byte("&apos;"))
		r.Write(tokens)
		r.WriteByte(lex.ItemSinglequote)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderFileAnnotationRef(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderFileAnnotationRefID(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderFileAnnotationRefSpace(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemSpace)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderFileAnnotationRefText(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemDoublequote)
		tokens := html.EscapeHTML(node.Tokens)
		tokens = bytes.ReplaceAll(tokens, []byte("'"), []byte("&apos;"))
		r.Write(tokens)
		r.WriteByte(lex.ItemDoublequote)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderYamlFrontMatterCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(parse.YamlFrontMatterMarker)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderYamlFrontMatterContent(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderYamlFrontMatterOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(parse.YamlFrontMatterMarker)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderYamlFrontMatter(node *ast.Node, entering bool) ast.WalkStatus {
	r.Newline()
	if !entering && !r.isLastNode(r.Tree.Root, node) {
		if r.withoutKramdownBlockIAL(node) {
			r.WriteByte(lex.ItemNewline)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHtmlEntity(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.HtmlEntityTokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBackslashContent(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBackslash(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemBackslash)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderToC(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("[toc]\n\n")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderFootnotesRef(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("[" + util.BytesToStr(node.Tokens) + "]")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderFootnotesDefBlock(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderFootnotesDef(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Writer = &bytes.Buffer{}
		r.NodeWriterStack = append(r.NodeWriterStack, r.Writer)
		r.WriteString("[" + util.BytesToStr(node.Tokens) + "]: ")
	} else {
		writer := r.NodeWriterStack[len(r.NodeWriterStack)-1]
		r.NodeWriterStack = r.NodeWriterStack[:len(r.NodeWriterStack)-1]
		buf := writer.String()
		lines := strings.Split(buf, "\n")
		contentBuf := bytes.Buffer{}
		for i, line := range lines {
			if 0 == i {
				contentBuf.WriteString(line + "\n")
			} else {
				if "" == line {
					contentBuf.WriteString("\n")
				} else {
					contentBuf.WriteString("    " + line + "\n")
				}
			}
		}
		r.NodeWriterStack[len(r.NodeWriterStack)-1].Write(contentBuf.Bytes())
		r.Writer = r.NodeWriterStack[len(r.NodeWriterStack)-1]
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmojiAlias(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmojiImg(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmojiUnicode(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmoji(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

// tableCellStructIALTokens 提取单元格的合并结构与对齐样式，供 Markdown 往返保留。
func tableCellStructIALTokens(node *ast.Node) []byte {
	var structural [][]string
	hasTextAlign := false
	styleIndex := -1
	for _, kv := range node.KramdownIAL {
		if "colspan" == kv[0] || "rowspan" == kv[0] || ("class" == kv[0] && "fn__none" == kv[1]) {
			structural = append(structural, kv)
		} else if "style" == kv[0] {
			keepStyle := false
			for _, declaration := range strings.Split(kv[1], ";") {
				property, _, found := strings.Cut(declaration, ":")
				if !found {
					continue
				}
				property = strings.TrimSpace(property)
				if strings.EqualFold(property, "text-align") {
					hasTextAlign = true
					keepStyle = true
				} else if strings.EqualFold(property, "vertical-align") {
					keepStyle = true
				}
			}
			if keepStyle {
				styleIndex = len(structural)
				structural = append(structural, kv)
			}
		}
	}
	if !hasTextAlign && node.TableCellAlign != tableHeadColumnAlign(node) {
		align := "start"
		switch node.TableCellAlign {
		case 1:
			align = "left"
		case 2:
			align = "center"
		case 3:
			align = "right"
		}
		if 0 <= styleIndex {
			style := strings.TrimSpace(structural[styleIndex][1])
			if "" != style && !strings.HasSuffix(style, ";") {
				style += ";"
			}
			structural[styleIndex] = []string{"style", style + " text-align: " + align + ";"}
		} else {
			structural = append(structural, []string{"style", "text-align: " + align + ";"})
		}
	}
	if 0 == len(structural) {
		return nil
	}
	return parse.IAL2Tokens(structural)
}

// tableCellFullIALTokens 输出单元格属性，并为旧格式中的逐格对齐补充样式。
func tableCellFullIALTokens(node *ast.Node) []byte {
	ial := make([][]string, len(node.KramdownIAL))
	for i, kv := range node.KramdownIAL {
		ial[i] = append([]string(nil), kv...)
	}
	if node.TableCellAlign != tableHeadColumnAlign(node) {
		styleIndex := -1
		hasTextAlign := false
		for i, kv := range ial {
			if "style" != kv[0] {
				continue
			}
			styleIndex = i
			for _, declaration := range strings.Split(kv[1], ";") {
				property, _, found := strings.Cut(declaration, ":")
				if found && strings.EqualFold(strings.TrimSpace(property), "text-align") {
					hasTextAlign = true
				}
			}
		}
		if !hasTextAlign {
			align := "start"
			switch node.TableCellAlign {
			case 1:
				align = "left"
			case 2:
				align = "center"
			case 3:
				align = "right"
			}
			if 0 <= styleIndex {
				style := strings.TrimSpace(ial[styleIndex][1])
				if "" != style && !strings.HasSuffix(style, ";") {
					style += ";"
				}
				ial[styleIndex][1] = style + " text-align: " + align + ";"
			} else {
				ial = append(ial, []string{"style", "text-align: " + align + ";"})
			}
		}
	}
	if 0 == len(ial) {
		return nil
	}
	return parse.IAL2Tokens(ial)
}

// tableHeadColumnAlign 返回旧格式表格在同一列的表头对齐方式。
func tableHeadColumnAlign(node *ast.Node) int {
	if nil == node.Parent || nil == node.Parent.Parent {
		return 0
	}
	column := 0
	for previous := node.Previous; nil != previous; previous = previous.Previous {
		if ast.NodeTableCell == previous.Type {
			column++
		}
	}
	table := node.Parent.Parent
	if ast.NodeTableHead == table.Type {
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

func (r *FormatRenderer) renderTableCell(node *ast.Node, entering bool) ast.WalkStatus {
	padding := node.TableCellContentMaxWidth - node.TableCellContentWidth
	if entering {
		r.WriteByte(lex.ItemPipe)
		if nil != node.TableCellRich {
			ial := append([][]string(nil), node.KramdownIAL...)
			ial = append(ial, []string{ast.TableCellRichIAL, node.TableCellRich.Encode()})
			r.Write(parse.IAL2Tokens(ial))
		}
		if !r.Options.ProtyleWYSIWYG {
			r.WriteByte(lex.ItemSpace)
			switch node.TableCellAlign {
			case 2:
				r.Write(bytes.Repeat([]byte{lex.ItemSpace}, padding/2))
			case 3:
				r.Write(bytes.Repeat([]byte{lex.ItemSpace}, padding))
			}
		}
		if r.Options.KramdownSpanIAL && nil == node.TableCellRich {
			r.Write(tableCellFullIALTokens(node))
		}
		// 表格合并单元格的 colspan/rowspan/fn__none 是结构属性，必须随 markdown 往返保留。
		// 当 KramdownSpanIAL 渲染选项关闭时（如思源 html2BlockDOM），renderKramdownSpanIAL 不输出
		// NodeKramdownSpanIAL 子节点，这里从 KramdownIAL 手动补出，避免合并信息丢失。
		// 选项开启时由 renderKramdownSpanIAL 统一输出，此处跳过以免重复。
		if !r.Options.KramdownSpanIAL && nil == node.TableCellRich {
			if ialTokens := tableCellStructIALTokens(node); nil != ialTokens {
				r.Write(ialTokens)
			}
		}
	} else {
		if !r.Options.ProtyleWYSIWYG {
			switch node.TableCellAlign {
			case 2:
				r.Write(bytes.Repeat([]byte{lex.ItemSpace}, padding/2))
			case 3:
			default:
				r.Write(bytes.Repeat([]byte{lex.ItemSpace}, padding))
			}
			r.WriteByte(lex.ItemSpace)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTableRow(node *ast.Node, entering bool) ast.WalkStatus {
	if !entering {
		r.WriteByte(lex.ItemPipe)
		if style := node.IALAttr("style"); r.Options.KramdownSpanIAL && "" != style {
			r.Write(parse.IAL2Tokens([][]string{{"row-style", style}}))
		}
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTableHead(node *ast.Node, entering bool) ast.WalkStatus {
	if !entering {
		headRow := node.FirstChild
		for th := headRow.FirstChild; nil != th; th = th.Next {
			if ast.NodeKramdownSpanIAL == th.Type {
				continue
			}

			align := th.TableCellAlign
			switch align {
			case 0:
				r.WriteString("| -")
				if padding := th.TableCellContentMaxWidth - 1; 0 < padding {
					r.Write(bytes.Repeat([]byte{lex.ItemHyphen}, padding))
				}
				if !r.Options.ProtyleWYSIWYG {
					r.WriteByte(lex.ItemSpace)
				}
			case 1:
				r.WriteString("| :-")
				if padding := th.TableCellContentMaxWidth - 2; 0 < padding {
					r.Write(bytes.Repeat([]byte{lex.ItemHyphen}, padding))
				}
				if !r.Options.ProtyleWYSIWYG {
					r.WriteByte(lex.ItemSpace)
				}
			case 2:
				r.WriteString("| :-")
				if padding := th.TableCellContentMaxWidth - 3; 0 < padding {
					r.Write(bytes.Repeat([]byte{lex.ItemHyphen}, padding))
				}
				r.WriteString(": ")
			case 3:
				r.WriteString("| -")
				if padding := th.TableCellContentMaxWidth - 2; 0 < padding {
					r.Write(bytes.Repeat([]byte{lex.ItemHyphen}, padding))
				}
				r.WriteString(": ")
			}
		}
		r.WriteString("|\n")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTable(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		// 遍历单元格算出最大宽度

		var cells [][]*ast.Node
		cells = append(cells, []*ast.Node{})

		headRow := node.ChildByType(ast.NodeTableHead)
		if nil == headRow || nil == headRow.FirstChild || nil == node.FirstChild {
			return ast.WalkSkipChildren
		}

		for n := headRow.FirstChild.FirstChild; nil != n; n = n.Next {
			cells[0] = append(cells[0], n)
		}

		i := 1
		for tableRow := node.FirstChild.Next; nil != tableRow; tableRow = tableRow.Next {
			cells = append(cells, []*ast.Node{})
			for n := tableRow.FirstChild; nil != n; n = n.Next {
				cells[i] = append(cells[i], n)
			}
			i++
		}

		var maxWidth int
		for col := 0; col < len(cells[0]); col++ {
			for row := 0; row < len(cells) && col < len(cells[row]); row++ {
				cells[row][col].TableCellContentWidth = cells[row][col].TokenLen()
				// 自动添加空格会导致单元格宽度发生变化
				if r.Options.AutoSpace {
					ret := 0
					// 遍历字节点，将可能会多出来的空格计算出来
					ast.Walk(cells[row][col], func(n *ast.Node, entering bool) ast.WalkStatus {
						if !entering {
							return ast.WalkContinue
						}
						// 空格仅一个字节，可以直接计算长度
						ret += len(r.Space(n.Tokens)) - len(n.Tokens)
						return ast.WalkContinue
					})
					cells[row][col].TableCellContentWidth += ret
				}
				if maxWidth < cells[row][col].TableCellContentWidth {
					maxWidth = cells[row][col].TableCellContentWidth
				}
			}
			for row := 0; row < len(cells) && col < len(cells[row]); row++ {
				cells[row][col].TableCellContentMaxWidth = maxWidth
			}
			maxWidth = 0
		}
	} else {
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			if r.withoutKramdownBlockIAL(node) {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrikethrough(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.TextAutoSpacePrevious(node)
	} else {
		r.TextAutoSpaceNext(node)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrikethrough1OpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemTilde)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrikethrough1CloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemTilde)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrikethrough2OpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("~~")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrikethrough2CloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("~~")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLinkTitle(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if nil != node.Previous && ast.NodeLinkSpace != node.Previous.Type {
			// 图片引用 ![text][label] 的标题来自链接引用定义，和链接地址之间没有空格节点
			r.WriteByte(lex.ItemSpace)
		}
		r.WriteByte(lex.ItemDoublequote)
		r.Write(html.EscapeHTML(node.Tokens))
		r.WriteByte(lex.ItemDoublequote)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLinkDest(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		tokens := node.Tokens
		tokens = r.LinkPath(tokens)
		if r.ParseOptions.VditorWYSIWYG || r.ParseOptions.VditorIR {
			tokens = []byte(r.EncodeLinkSpace(string(tokens)))
		}
		r.Write(tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLinkSpace(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemSpace)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLinkText(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		var tokens []byte
		if r.Options.AutoSpace {
			tokens = r.Space(node.Tokens)
		} else {
			tokens = node.Tokens
		}
		r.Write(tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCloseParen(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemCloseParen)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderOpenParen(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemOpenParen)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderGreater(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemGreater)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLess(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemLess)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCloseBrace(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemCloseBrace)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderOpenBrace(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemOpenBrace)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCloseBracket(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemCloseBracket)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderOpenBracket(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemOpenBracket)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBang(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemBang)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderImage(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderLink(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.LinkTextAutoSpacePrevious(node)
		if 3 == node.LinkType {
			text := r.linkRefText(node)
			if bytes.Equal(text, node.LinkRefLabel) {
				r.WriteString("[" + util.BytesToStr(text) + "]")
				if needLinkRefBrackets(node) {
					r.WriteString("[]")
				}
			} else {
				r.WriteString("[" + util.BytesToStr(text) + "][" + util.BytesToStr(node.LinkRefLabel) + "]")
			}
			return ast.WalkSkipChildren
		}
		if 1 == node.LinkType {
			dest := node.ChildByType(ast.NodeLinkDest).Tokens
			if nil != node.Parent && ast.NodeLinkRefDef == node.Parent.Type {
				dest = escapeLinkRefDest(dest)
			}
			r.Write(dest)
			return ast.WalkSkipChildren
		}
	} else {
		r.LinkTextAutoSpaceNext(node)
	}
	return ast.WalkContinue
}

// needLinkRefBrackets 判断链接引用 [text] 后是否需要保留 []，否则后面的内容会被解析为该链接的标签、地址或者链接引用定义。
func needLinkRefBrackets(node *ast.Node) bool {
	next := node.Next
	for nil != next && ast.NodeText == next.Type && 1 > len(next.Tokens) {
		next = next.Next
	}
	if nil == next {
		return false
	}
	switch next.Type {
	case ast.NodeLink:
		return 1 != next.LinkType
	case ast.NodeFootnotesRef:
		return true
	case ast.NodeText:
		switch next.Tokens[0] {
		case lex.ItemOpenBracket, lex.ItemOpenParen:
			return true
		case lex.ItemColon:
			if nil != node.Previous {
				return false
			}
			// 地址后还有其他文本的不是链接引用定义
			rest := bytes.TrimLeft(next.Tokens[1:], " \t")
			end := bytes.IndexAny(rest, " \t")
			if 0 > end {
				return true
			}
			rest = bytes.TrimLeft(rest[end:], " \t")
			return 1 > len(rest) || bytes.IndexByte([]byte("\"'("), rest[0]) >= 0
		}
	}
	return false
}

// linkRefText 返回链接引用 [text][label] 中的 text，其中可能包含强调、行级代码、图片和软换行等多个行级节点。
func (r *FormatRenderer) linkRefText(node *ast.Node) []byte {
	var children []*ast.Node
	for n := node.FirstChild; nil != n; n = n.Next {
		switch n.Type {
		case ast.NodeOpenBracket, ast.NodeCloseBracket, ast.NodeOpenParen, ast.NodeLinkDest, ast.NodeLinkSpace, ast.NodeLinkTitle, ast.NodeCloseParen:
		default:
			children = append(children, n)
		}
	}
	if 1 == len(children) && ast.NodeLinkText == children[0].Type {
		return children[0].Tokens
	}

	writer, lastOut := r.Writer, r.LastOut
	r.Writer, r.LastOut = &bytes.Buffer{}, lex.ItemOpenBracket
	for _, n := range children {
		ast.Walk(n, r.renderNode)
	}
	text := r.Writer.Bytes()
	r.Writer, r.LastOut = writer, lastOut
	return text
}

func (r *FormatRenderer) renderHTML(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.newlineBeforeBlock(node)
		tokens := node.Tokens
		tokens = r.tagSrcPath(tokens)
		r.Write(tokens)
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			if r.withoutKramdownBlockIAL(node) {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderInlineHTML(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderDocument(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Writer = &bytes.Buffer{}
		r.NodeWriterStack = append(r.NodeWriterStack, r.Writer)
	} else {
		r.NodeWriterStack = r.NodeWriterStack[:len(r.NodeWriterStack)-1]
		var buf []byte
		if r.Options.KeepParagraphBeginningSpace {
			buf = bytes.TrimRight(r.Writer.Bytes(), " \t\n")
			buf = bytes.TrimLeft(buf, "\n")
		} else {
			buf = bytes.Trim(r.Writer.Bytes(), " \t\n")
		}
		r.Writer.Reset()
		r.Write(buf)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderParagraph(node *ast.Node, entering bool) ast.WalkStatus {
	if !entering {
		if !r.Options.KeepParagraphBeginningSpace && nil != node.FirstChild {
			node.FirstChild.Tokens = bytes.TrimSpace(node.FirstChild.Tokens)
		}

		if node.ParentIs(ast.NodeTableCell) {
			if nil != node.Next && ast.NodeText != node.Next.Type {
				r.WriteString("<br /><br />")
			}
			return ast.WalkContinue
		}

		if r.withoutKramdownBlockIAL(node) {
			r.Newline()
		}

		inTightList := false
		lastListItemLastPara := false
		if parent := node.Parent; nil != parent {
			if ast.NodeListItem == parent.Type || ast.NodeMindmapItem == parent.Type { // ListItem.Paragraph
				listItem := parent
				if nil != listItem.Parent && nil != listItem.Parent.ListData {
					// 必须通过列表（而非列表项）上的紧凑标识判断，因为在设置该标识时仅设置了 List.Tight
					// 设置紧凑标识的具体实现可参考函数 List.Finalize()
					inTightList = listItem.Parent.ListData.Tight

					if nextItem := listItem.Next; nil == nextItem {
						nextPara := node.Next
						lastListItemLastPara = nil == nextPara
					}
				} else {
					inTightList = true
				}
			}
		}

		if !inTightList || (lastListItemLastPara) {
			if r.withoutKramdownBlockIAL(node) {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderText(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		var tokens []byte
		if r.Options.AutoSpace {
			tokens = r.Space(node.Tokens)
		} else {
			tokens = node.Tokens
		}

		if r.Options.FixTermTypo {
			tokens = r.FixTermTypo(tokens)
		}
		if r.PreserveTextCodeFences {
			tokens = escapeTextCodeFences(node, tokens)
		}
		tokens = escapeSetextHeadingMarkersInListParagraph(node, tokens)
		if r.ParseOptions.Tabs {
			tokens = escapeTabsParagraphMarkers(node, tokens, true)
		}
		if (nil == node.Previous || ast.NodeTaskListItemMarker == node.Previous.Type) &&
			nil != node.Parent.Parent && nil != node.Parent.Parent.ListData && 3 == node.Parent.Parent.ListData.Typ {
			if ' ' == r.LastOut {
				tokens = bytes.TrimPrefix(tokens, []byte(" "))
				if bytes.HasPrefix(tokens, []byte(editor.Caret+" ")) {
					tokens = bytes.TrimPrefix(tokens, []byte(editor.Caret+" "))
					tokens = append(editor.CaretTokens, tokens...)
				}
			}
		}

		r.Write(tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeSpan(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if r.Options.AutoSpace {
			if text := node.PreviousNodeText(); "" != text {
				lastc, _ := utf8.DecodeLastRuneInString(text)
				if unicode.IsLetter(lastc) || unicode.IsDigit(lastc) {
					r.WriteByte(lex.ItemSpace)
				}
			}
		}
	} else {
		if r.Options.AutoSpace {
			if text := node.NextNodeText(); "" != text {
				firstc, _ := utf8.DecodeRuneInString(text)
				if unicode.IsLetter(firstc) || unicode.IsDigit(firstc) {
					r.WriteByte(lex.ItemSpace)
				}
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeSpanOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemBacktick)
		if 1 < node.Parent.CodeMarkerLen {
			r.WriteByte(lex.ItemBacktick)
			text := util.BytesToStr(node.Next.Tokens)
			firstc, _ := utf8.DecodeRuneInString(text)
			if '`' == firstc {
				r.WriteByte(lex.ItemSpace)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeSpanContent(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		tokens := node.Tokens
		if node.ParentIs(ast.NodeTableCell) {
			tokens = bytes.ReplaceAll(tokens, []byte("|"), []byte("\\|"))
			tokens = bytes.ReplaceAll(tokens, []byte("<br/>"), nil)
		}
		r.Write(tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeSpanCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if 1 < node.Parent.CodeMarkerLen {
			text := util.BytesToStr(node.Previous.Tokens)
			lastc, _ := utf8.DecodeLastRuneInString(text)
			if '`' == lastc {
				r.WriteByte(lex.ItemSpace)
			}
			r.WriteByte(lex.ItemBacktick)
		}
		r.WriteByte(lex.ItemBacktick)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderInlineMath(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if r.Options.AutoSpace {
			if text := node.PreviousNodeText(); "" != text {
				lastc, _ := utf8.DecodeLastRuneInString(text)
				if unicode.IsLetter(lastc) || unicode.IsDigit(lastc) {
					r.WriteByte(lex.ItemSpace)
				}
			}
		}
	} else {
		if r.Options.AutoSpace {
			if text := node.NextNodeText(); "" != text {
				firstc, _ := utf8.DecodeRuneInString(text)
				if unicode.IsLetter(firstc) || unicode.IsDigit(firstc) {
					r.WriteByte(lex.ItemSpace)
				}
			}
		}
	}
	return ast.WalkContinue
}
func (r *FormatRenderer) renderInlineMathOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemDollar)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderInlineMathContent(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderInlineMathCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemDollar)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMathBlockCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(parse.MathBlockMarker)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMathBlockContent(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMathBlockOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(parse.MathBlockMarker)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderMathBlock(node *ast.Node, entering bool) ast.WalkStatus {
	r.Newline()
	if !entering && !r.isLastNode(r.Tree.Root, node) {
		if r.withoutKramdownBlockIAL(node) {
			r.WriteByte(lex.ItemNewline)
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeBlockCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		r.Write(node.Tokens)
		r.Newline()
		if !r.isLastNode(r.Tree.Root, node) {
			if r.withoutKramdownBlockIAL(node.Parent) {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeBlockCode(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeBlockInfoMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.CodeBlockInfo)
		r.WriteByte(lex.ItemNewline)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeBlockOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Write(node.Tokens)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderCodeBlock(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
		if !node.IsFencedCodeBlock {
			r.Write(bytes.Repeat([]byte{lex.ItemBacktick}, 3))
			r.WriteByte(lex.ItemNewline)
			r.Write(node.FirstChild.Tokens)
			r.Write(bytes.Repeat([]byte{lex.ItemBacktick}, 3))
			r.Newline()
			if !r.isLastNode(r.Tree.Root, node) {
				if r.withoutKramdownBlockIAL(node) {
					r.WriteByte(lex.ItemNewline)
				}
			}
			return ast.WalkSkipChildren
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmphasis(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.TextAutoSpacePrevious(node)
	} else {
		r.TextAutoSpaceNext(node)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmAsteriskOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemAsterisk)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmAsteriskCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemAsterisk)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmUnderscoreOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemUnderscore)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderEmUnderscoreCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteByte(lex.ItemUnderscore)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrong(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.TextAutoSpacePrevious(node)
	} else {
		r.TextAutoSpaceNext(node)
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrongA6kOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("**")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrongA6kCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("**")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrongU8eOpenMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("__")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderStrongU8eCloseMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString("__")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockquote(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.newlineBeforeBlock(node)
		r.Writer = &bytes.Buffer{}
		r.NodeWriterStack = append(r.NodeWriterStack, r.Writer)
	} else {
		writer := r.NodeWriterStack[len(r.NodeWriterStack)-1]
		r.NodeWriterStack = r.NodeWriterStack[:len(r.NodeWriterStack)-1]

		blockquoteLines := bytes.Buffer{}
		buf := writer.Bytes()
		lines := bytes.Split(buf, []byte{lex.ItemNewline})
		length := len(lines)
		if 2 < length && lex.IsBlank(lines[length-1]) && lex.IsBlank(lines[length-2]) {
			lines = lines[:length-1]
		}
		if 1 == len(r.NodeWriterStack) { // 已经是根这一层
			length = len(lines)
			if 1 < length && lex.IsBlank(lines[length-1]) {
				lines = lines[:length-1]
			}
		}

		length = len(lines)
		for _, line := range lines {
			if 0 == len(line) {
				blockquoteLines.WriteString(">\n")
				continue
			}

			if lex.ItemGreater == line[0] {
				blockquoteLines.WriteString(">")
			} else {
				blockquoteLines.WriteString("> ")
			}
			blockquoteLines.Write(line)
			blockquoteLines.WriteByte(lex.ItemNewline)
		}
		buf = bytes.TrimSpace(blockquoteLines.Bytes())
		writer.Reset()
		writer.Write(buf)
		r.NodeWriterStack[len(r.NodeWriterStack)-1].Write(writer.Bytes())
		r.Writer = r.NodeWriterStack[len(r.NodeWriterStack)-1]
		buf = bytes.TrimSpace(r.Writer.Bytes())
		r.Writer.Reset()
		r.Write(buf)
		if !node.ParentIs(ast.NodeTableCell) { // 在表格中不能换行，否则会破坏表格的排版 https://github.com/Vanessa219/vditor/issues/368
			if r.withoutKramdownBlockIAL(node) {
				r.WriteString("\n\n")
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderBlockquoteMarker(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHeading(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.newlineBeforeBlock(node)
		if !node.HeadingSetext {
			r.Write(bytes.Repeat([]byte{lex.ItemCrosshatch}, node.HeadingLevel))
			r.WriteByte(lex.ItemSpace)
		}
	} else {
		if node.HeadingSetext {
			r.WriteByte(lex.ItemNewline)
			contentLen := r.setextHeadingLen(node)
			if 1 == node.HeadingLevel {
				r.WriteString(strings.Repeat("=", contentLen))
			} else if 2 == node.HeadingLevel {
				r.WriteString(strings.Repeat("-", contentLen))
			}
		}

		if !node.ParentIs(ast.NodeTableCell) {
			if r.withoutKramdownBlockIAL(node) {
				r.Newline()
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHeadingC8hMarker(node *ast.Node, entering bool) ast.WalkStatus {
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHeadingID(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.WriteString(" {" + util.BytesToStr(node.Tokens) + "}")
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderList(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.newlineBeforeBlock(node)
		r.Writer = &bytes.Buffer{}
		r.NodeWriterStack = append(r.NodeWriterStack, r.Writer)
	} else {
		writer := r.NodeWriterStack[len(r.NodeWriterStack)-1]
		r.NodeWriterStack = r.NodeWriterStack[:len(r.NodeWriterStack)-1]
		r.NodeWriterStack[len(r.NodeWriterStack)-1].Write(writer.Bytes())
		r.Writer = r.NodeWriterStack[len(r.NodeWriterStack)-1]
		buf := bytes.TrimSpace(r.Writer.Bytes())
		r.Writer.Reset()
		r.Write(buf)
		if !node.ParentIs(ast.NodeTableCell) {
			if r.withoutKramdownBlockIAL(node) {
				r.WriteString("\n\n")
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderListItem(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Writer = &bytes.Buffer{}
		r.NodeWriterStack = append(r.NodeWriterStack, r.Writer)
		if r.Options.KramdownBlockIAL && nil != node.Next && ast.NodeKramdownBlockIAL == node.Next.Type {
			liIAL := node.Next
			r.Write(liIAL.Tokens)
		}
		if nil != node.FirstChild && (ast.NodeList == node.FirstChild.Type || ast.NodeMindmap == node.FirstChild.Type) {
			r.Newline()
		}
	} else {
		writer := r.NodeWriterStack[len(r.NodeWriterStack)-1]
		r.NodeWriterStack = r.NodeWriterStack[:len(r.NodeWriterStack)-1]
		indent := len(node.ListData.Marker) + 1
		if 1 == node.ListData.Typ && 3 > indent {
			indent++
		}
		if 3 == node.ListData.Typ {
			if 0 == node.ListData.BulletChar || (('*' == node.ListData.BulletChar || '-' == node.ListData.BulletChar) && nil != node.FirstChild.Next && ast.NodeCallout == node.FirstChild.Next.Type) {
				indent += 4
			}
		}

		indentSpaces := bytes.Repeat([]byte{lex.ItemSpace}, indent)
		indentedLines := bytes.Buffer{}
		buf := writer.Bytes()
		lines := bytes.Split(buf, []byte{lex.ItemNewline})
		for _, line := range lines {
			if 0 == len(line) {
				indentedLines.WriteByte(lex.ItemNewline)
				continue
			}
			indentedLines.Write(indentSpaces)
			indentedLines.Write(line)
			indentedLines.WriteByte(lex.ItemNewline)
		}
		buf = indentedLines.Bytes()
		if indent < len(buf) {
			buf = buf[indent:]
		}

		listItemBuf := bytes.Buffer{}
		if 1 == node.ListData.Typ || (3 == node.ListData.Typ && 0 == node.ListData.BulletChar) {
			if 0 == node.ListData.Num && 0 == node.ListData.Delimiter {
				listItemBuf.Write(node.ListData.Marker)
			} else {
				listItemBuf.WriteString(strconv.Itoa(node.ListData.Num) + string(node.ListData.Delimiter))
			}
		} else {
			if "" != r.Options.UnorderedListMarker {
				listItemBuf.WriteString(r.Options.UnorderedListMarker)
			} else {
				listItemBuf.Write(node.ListData.Marker)
			}
		}
		listItemBuf.WriteByte(lex.ItemSpace)
		buf = append(listItemBuf.Bytes(), buf...)
		if node.ParentIs(ast.NodeTableCell) {
			buf = bytes.ReplaceAll(buf, []byte("\n"), nil)
		}
		writer.Reset()
		writer.Write(buf)
		buf = writer.Bytes()
		if node.ParentIs(ast.NodeTableCell) {
			buf = bytes.ReplaceAll(buf, []byte("\n"), nil)
		}
		r.NodeWriterStack[len(r.NodeWriterStack)-1].Write(buf)
		r.Writer = r.NodeWriterStack[len(r.NodeWriterStack)-1]
		buf = bytes.TrimSpace(r.Writer.Bytes())
		r.Writer.Reset()
		r.Write(buf)
		if !node.ParentIs(ast.NodeTableCell) {
			r.WriteString("\n")
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderTaskListItemMarker(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		marker := r.NormalizedTaskListItemMarker(node)
		r.WriteByte(lex.ItemOpenBracket)
		r.WriteByte(marker)
		r.WriteByte(lex.ItemCloseBracket)
	} else {
		r.WriteByte(' ')
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderThematicBreak(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if node.ParentIs(ast.NodeTableCell) {
			r.WriteString("<hr/>")
		} else {
			r.WriteString("---")
			if r.withoutKramdownBlockIAL(node) {
				r.WriteByte(lex.ItemNewline)
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderHardBreak(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		if !r.Options.SoftBreak2HardBreak {
			r.WriteString("\\\n")
		} else {
			if node.ParentIs(ast.NodeTableCell) {
				r.WriteString("<br/>")
			} else {
				r.WriteByte(lex.ItemNewline)
			}
		}
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) renderSoftBreak(node *ast.Node, entering bool) ast.WalkStatus {
	if entering {
		r.Newline()
	}
	return ast.WalkContinue
}

func (r *FormatRenderer) withoutKramdownBlockIAL(node *ast.Node) bool {
	return !r.Options.KramdownBlockIAL || 0 == len(node.KramdownIAL) || nil == node.Next || ast.NodeKramdownBlockIAL != node.Next.Type
}

func (r *FormatRenderer) newlineBeforeBlock(node *ast.Node) {
	if !node.ParentIs(ast.NodeTableCell) && nil != node.Previous && (!node.Previous.IsBlock() && ast.NodeKramdownBlockIAL != node.Previous.Type && ast.NodeTaskListItemMarker != node.Previous.Type) {
		r.Newline()
	}
}
