package render

import (
	"regexp"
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

func TestMermaidToD2ModuleColours(t *testing.T) {
	src := `flowchart LR
  subgraph edge["边缘计量面"]
    E1["令牌缓存"] --> E2["余额闸门"]
  end
  subgraph data["数据层"]
    P1[("pg")]
  end
  E2 --> P1
  E1 --> E2
`
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	for _, want := range []string{
		"classes: {",
		`mod0: { style: { fill: "#EAF1FE"; stroke: "#2F6FEB"; font-color: "#16325C"; border-radius: 8 } }`,
		`mod1: { style: { fill: "#E8F6EE"; stroke: "#1F8A4C"; font-color: "#0E3B24"; border-radius: 8 } }`,
		`n_E1.class: mod0`,
		`n_P1.class: mod1`,
		`style: { fill: "#F6F9FF"; stroke: "#2F6FEB"; stroke-width: 2; stroke-dash: 4`,
		`c_edge.n_E2 -> c_data.n_P1`,
		`style.stroke: "#6E93D8"`,
	} {
		if !strings.Contains(d2, want) {
			t.Errorf("d2 missing %q:\n%s", want, d2)
		}
	}
	// An edge inside one module keeps the neutral stroke.
	if strings.Contains(d2, "c_edge.n_E1 -> c_edge.n_E2 {\n  style.stroke") {
		t.Errorf("intra-module edge should stay neutral:\n%s", d2)
	}
}

func TestMermaidToD2DarkPalette(t *testing.T) {
	src := `flowchart TB
  subgraph a["甲"]
    A1["节点"]
  end
`
	light, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	dark, ok := mermaidToD2Theme(src, true)
	if !ok {
		t.Fatal("dark conversion failed")
	}
	if light == dark {
		t.Fatal("dark palette should produce a different source")
	}
	if !strings.Contains(dark, "#16233B") || !strings.Contains(dark, "#6EA8FF") {
		t.Fatalf("dark palette colours missing:\n%s", dark)
	}
	if strings.Contains(dark, "#EAF1FE") {
		t.Fatalf("dark source should not carry light fills:\n%s", dark)
	}
}

func TestMermaidToD2NoSubgraphStaysNeutral(t *testing.T) {
	src := "flowchart LR\n  A[\"一\"] --> B[\"二\"]\n"
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	if strings.Contains(d2, "classes:") || strings.Contains(d2, ".class:") {
		t.Fatalf("diagram without subgraphs should not get module classes:\n%s", d2)
	}
	if !strings.Contains(d2, "n_A -> n_B") {
		t.Fatalf("edge missing:\n%s", d2)
	}
}

func TestMermaidToD2NestedPaths(t *testing.T) {
	src := `flowchart TB
  subgraph cloud["云上环境"]
    subgraph vpc["VPC"]
      A["网关"] --> B["服务"]
    end
    C["对象存储"]
  end
  D["客户端"]
  D --> A
  B --> C
`
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	for _, want := range []string{
		`c_cloud.c_vpc.n_A -> c_cloud.c_vpc.n_B`,
		`n_D -> c_cloud.c_vpc.n_A`,
		`c_cloud.c_vpc.n_B -> c_cloud.n_C`,
		`c_vpc: "VPC" {`,
		`fill: "transparent"`,
	} {
		if !strings.Contains(d2, want) {
			t.Errorf("d2 missing %q:\n%s", want, d2)
		}
	}
	if strings.Contains(d2, "\nc_vpc.") {
		t.Errorf("nested keys must be fully qualified:\n%s", d2)
	}
}

func TestMermaidToD2SubgraphLabelLineBreaks(t *testing.T) {
	src := `flowchart TB
  subgraph edge["边缘计量面<br/>与风控"]
    E1["令牌缓存"] --> E2["余额闸门"]
  end
  E2 --> P1["计费账本"]
`
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	if !strings.Contains(d2, `c_edge: "边缘计量面\n与风控" {`) {
		t.Fatalf("subgraph label kept <br/> literally:\n%s", d2)
	}
	if strings.Contains(d2, "<br/>") {
		t.Fatalf("subgraph label still contains markup:\n%s", d2)
	}
}

func TestMermaidToD2SubgraphLabelBare(t *testing.T) {
	src := `flowchart TB
  subgraph 边缘计量面
    E1["令牌缓存"]
  end
  E1 --> E2["余额闸门"]
`
	d2, ok := mermaidToD2(src)
	if !ok {
		t.Fatal("conversion failed")
	}
	if !regexp.MustCompile(`c\w*: "边缘计量面" \{`).MatchString(d2) {
		t.Fatalf("bare subgraph label lost:\n%s", d2)
	}
}
