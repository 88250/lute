package parse

import (
	"testing"

	"github.com/88250/lute/ast"
	"github.com/88250/lute/editor"
)

func TestHeadingIDWithVditorWYSIWYGCaret(t *testing.T) {
	options := NewOptions()
	options.VditorWYSIWYG = true
	tree := Parse("", []byte("# Title {a"+editor.Caret+"b}"), options)
	id := tree.Root.FirstChild.ChildByType(ast.NodeHeadingID)
	if id == nil {
		t.Fatal("missing heading ID")
	}
	if got := string(id.Tokens); got != "ab" {
		t.Fatalf("heading ID = %q, want %q", got, "ab")
	}
}
