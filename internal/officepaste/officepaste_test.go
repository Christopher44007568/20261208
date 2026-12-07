package officepaste

import (
	"strings"
	"testing"
)

const wordPasteFixture = `
<html xmlns:o="urn:schemas-microsoft-com:office:office"
      xmlns:v="urn:schemas-microsoft-com:vml">
<body>
  <p class="MsoTitle">报告标题</p>
  <p class="MsoHeading2">第二章</p>
  <p style="outline-level:3">样式标题</p>
  <table class="MsoTableGrid">
    <tr><td>季度</td><td>金额</td></tr>
    <tr><td>Q1</td><td>100</td></tr>
  </table>
  <p>
    <a name="_com_1"></a>正文带批注
    <span class="MsoCommentReference"><a href="#_com_1">[1]</a></span>
  </p>
  <div style="mso-element:comment">
    <span class="MsoCommentText" o:author="张三" o:date="2026-12-08T00:00:00Z"
          commentid="1">请核实数据来源</span>
  </div>
  <p>
    <v:shape><v:imagedata o:href="https://cdn.example/vml.png"/></v:shape>
    <img src="https://cdn.example/real.png"/>
  </p>
  <script>track()</script>
</body>
</html>`

func TestProcessExtractsOfficeStructures(t *testing.T) {
	result := Process(wordPasteFixture, DefaultChunkSize)
	full := strings.Builder{}
	for _, chunk := range result.Chunks {
		full.WriteString(chunk.HTML)
	}
	html := full.String()

	if !strings.Contains(html, "<h1>报告标题</h1>") {
		t.Fatalf("MsoTitle should become h1: %q", html)
	}
	if !strings.Contains(html, "<h3>第二章</h3>") {
		t.Fatalf("MsoHeading2 should become h3: %q", html)
	}
	if !strings.Contains(html, "<h3") || !strings.Contains(html, "样式标题") {
		t.Fatalf("outline-level style should become heading: %q", html)
	}
	if !strings.Contains(html, "<table") || !strings.Contains(html, "<td>季度</td>") {
		t.Fatalf("table content lost: %q", html)
	}
	if strings.Contains(html, "<script") || strings.Contains(html, "track()") {
		t.Fatalf("script must not reach editor value: %q", html)
	}
	if strings.Contains(strings.ToLower(html), "mso-") {
		t.Fatalf("mso style properties should be cleaned: %q", html)
	}

	if result.Stats.Tables != 1 || result.Stats.Headings != 3 {
		t.Fatalf("stats wrong: %+v", result.Stats)
	}
	if result.Stats.Images != 2 {
		t.Fatalf("both vml and regular images expected, got %+v", result.Stats)
	}
	if !strings.Contains(html, `src="https://cdn.example/vml.png"`) ||
		!strings.Contains(html, `data-paste-src="https://cdn.example/vml.png"`) {
		t.Fatalf("vml image source missing: %q", html)
	}
	if strings.Contains(html, "<v:") || strings.Contains(html, "<o:") || strings.Contains(html, "<w:") {
		t.Fatalf("office custom tags must be unwrapped: %q", html)
	}
}

func TestProcessCollectsAnnotations(t *testing.T) {
	result := Process(wordPasteFixture, DefaultChunkSize)
	if len(result.Annotations) != 1 {
		t.Fatalf("annotations = %+v", result.Annotations)
	}
	note := result.Annotations[0]
	if note.ID != "1" || note.Author != "张三" || note.Text != "请核实数据来源" {
		t.Fatalf("annotation parsed wrong: %+v", note)
	}
	full := joinChunks(result.Chunks)
	if !strings.Contains(full, "paste-annotation") || !strings.Contains(full, "张三") {
		t.Fatalf("annotation aside missing: %q", full)
	}
	if !strings.Contains(full, "paste-annotation-ref") {
		t.Fatalf("inline annotation reference missing: %q", full)
	}
}

func TestChunksRespectSizeLimit(t *testing.T) {
	var builder strings.Builder
	for i := 0; i < 50; i++ {
		builder.WriteString("<p>")
		builder.WriteString(strings.Repeat("办公文档粘贴测试内容。", 40))
		builder.WriteString("</p>")
	}
	result := Process(builder.String(), 4096)
	if len(result.Chunks) < 3 {
		t.Fatalf("expected multiple chunks, got %d", len(result.Chunks))
	}
	for i, chunk := range result.Chunks {
		if chunk.Index != i {
			t.Fatalf("chunk index mismatch: %+v", chunk)
		}
	}
	reassembled := joinChunks(result.Chunks)
	if !strings.Contains(reassembled, "办公文档粘贴测试内容") {
		t.Fatalf("chunk reassembly lost content")
	}
}

func TestEmptyInputReturnsEmptyChunks(t *testing.T) {
	result := Process("", DefaultChunkSize)
	if len(result.Chunks) != 0 {
		t.Fatalf("empty input should have no chunks: %+v", result.Chunks)
	}
}

func joinChunks(chunks []Chunk) string {
	builder := strings.Builder{}
	for _, chunk := range chunks {
		builder.WriteString(chunk.HTML)
	}
	return builder.String()
}
