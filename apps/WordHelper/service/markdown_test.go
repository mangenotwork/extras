package service

import (
	"strings"
	"testing"
)

func TestMarkdownToHTMLHeading(t *testing.T) {
	out := MarkdownToHTML("# Hello\n\n## Sub Title")
	if !strings.Contains(out, "<h1>Hello</h1>") {
		t.Fatalf("缺少 h1: %q", out)
	}
	if !strings.Contains(out, "<h2>Sub Title</h2>") {
		t.Fatalf("缺少 h2: %q", out)
	}
}

func TestMarkdownToHTMLCodeBlock(t *testing.T) {
	out := MarkdownToHTML("```go\nfmt.Println(\"hi\")\n```")
	if !strings.Contains(out, "<pre><code") {
		t.Fatalf("缺少 pre/code: %q", out)
	}
	if !strings.Contains(out, "fmt.Println") {
		t.Fatalf("代码内容丢失: %q", out)
	}
}

func TestMarkdownToHTMLLink(t *testing.T) {
	out := MarkdownToHTML("[Go](https://go.dev)")
	if !strings.Contains(out, `href="https://go.dev"`) {
		t.Fatalf("缺少链接: %q", out)
	}
	if !strings.Contains(out, ">Go</a>") {
		t.Fatalf("缺少链接文字: %q", out)
	}
}

func TestMarkdownToHTMLTable(t *testing.T) {
	out := MarkdownToHTML("| a | b |\n|---|---|\n| 1 | 2 |")
	if !strings.Contains(out, "<table>") {
		t.Fatalf("缺少表格: %q", out)
	}
}

func TestMarkdownToHTMLSanitizeScript(t *testing.T) {
	out := MarkdownToHTML("<script>alert(1)</script>\n\nhello")
	if strings.Contains(out, "<script") || strings.Contains(out, "alert(1)") {
		t.Fatalf("bluemonday 未过滤危险内容: %q", out)
	}
	if !strings.Contains(out, "hello") {
		t.Fatalf("正常文本丢失: %q", out)
	}
}

func TestMarkdownToHTMLSanitizeOnerror(t *testing.T) {
	out := MarkdownToHTML(`<img src="x" onerror="alert(1)">`)
	if strings.Contains(out, "onerror") {
		t.Fatalf("未过滤 onerror 属性: %q", out)
	}
}

func TestMarkdownToHTMLEmpty(t *testing.T) {
	if out := MarkdownToHTML(""); out != "" {
		t.Fatalf("空 markdown 输出 = %q, want 空", out)
	}
}

func TestMarkdownToHTMLStrikethrough(t *testing.T) {
	out := MarkdownToHTML("~~strike~~")
	if strings.Contains(out, "~~") {
		t.Fatalf("删除线未转换: %q", out)
	}
}

func TestMarkdownToHTMLList(t *testing.T) {
	out := MarkdownToHTML("- a\n- b")
	// 开启了 EXTENSION_HARD_LINE_BREAK, li 内会额外出现 <br/>
	if !strings.Contains(out, "<ul>") || !strings.Contains(out, "<li>a") || !strings.Contains(out, "<li>b") {
		t.Fatalf("列表转换异常: %q", out)
	}
}
