package test

import (
	"strings"
	"testing"

	"github.com/88250/lute"
)

func TestCodeLanguageText(t *testing.T) {
	l := lute.New()
	l.SetProtyleWYSIWYG(true)
	for _, lang := range []string{"go", "a&b<c>"} {
		dom := l.Md2BlockDOM("```"+lang+"\nhello\n```", false)
		want := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(lang)
		if !strings.Contains(dom, ">"+want+"</span>") {
			t.Fatalf("language %q: %s", lang, dom)
		}
	}
}
