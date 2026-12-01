package render

import (
	"strings"
	"testing"
)

func TestMermaidToD2Simple(t *testing.T) {
	src := `flowchart LR
  A["候选版本"] --> B["契约回归"]
  B --> C{"通过?"}
  C -->|"是"| D["灰度"]
  C -.->|"否"| E["回滚"]
`
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	for _, want := range []string{
		"direction: right",
		`n_A: "候选版本"`,
		`n_C: "通过?" {`,
		"shape: diamond",
		`n_A -> n_B`,
		`n_C -> n_D: "是"`,
		"style.stroke-dash: 5",
	} {
		if !strings.Contains(d2, want) {
			t.Errorf("d2 missing %q:\n%s", want, d2)
		}
	}
}

func TestMermaidToD2Subgraph(t *testing.T) {
	src := `flowchart TB
  subgraph edge["边缘计量面"]
    E1["令牌缓存"]
    E2["余额闸门"]
  end
  subgraph data["数据层"]
    P1[("vorrel-pg")]
  end
  E1 --> E2
  E2 -.-> P1
`
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	for _, want := range []string{
		"c_edge: \"边缘计量面\" {",
		`n_E1: "令牌缓存"`,
		"shape: cylinder",
		"c_edge.n_E1 -> c_edge.n_E2",
		"c_edge.n_E2 -> c_data.n_P1",
	} {
		if !strings.Contains(d2, want) {
			t.Errorf("d2 missing %q:\n%s", want, d2)
		}
	}
}

func TestMermaidToD2RejectsNonFlowchart(t *testing.T) {
	if _, ok := mermaidToD2("sequenceDiagram\n  A->>B: hi\n"); ok {
		t.Fatal("sequence diagram should not convert")
	}
	if _, ok := mermaidToD2("flowchart LR\n A --> B & C\n"); ok {
		t.Fatal("multi-target edges should be rejected")
	}
}

func TestMermaidToD2LabelForms(t *testing.T) {
	src := `flowchart LR
  A -- 文本 --> B
  A ==>|粗| C
`
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	for _, want := range []string{`n_A -> n_B: "文本"`, `n_A -> n_C: "粗"`, "style.stroke-width: 3"} {
		if !strings.Contains(d2, want) {
			t.Errorf("d2 missing %q:\n%s", want, d2)
		}
	}
}
