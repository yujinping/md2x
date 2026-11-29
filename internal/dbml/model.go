package dbml

import "strings"

// Schema is the tolerant intermediate model used for documentation rendering.
// It intentionally does not validate SQL types: DBML is a documentation DSL,
// and a serial primary key referenced by an int foreign key is normal.
type Schema struct {
	Project  *Project
	Tables   []*Table
	Refs     []*Ref
	Enums    []*Enum
	Groups   []*Group
	Warnings []string
}

// Project is the optional top-level Project block.
type Project struct {
	Name         string
	Note         string
	DatabaseType string
}

// Table is one DBML table.
type Table struct {
	Name    string
	Alias   string
	Note    string
	Comment string
	Color   string
	Group   string
	Columns []*Column
	Indexes []*Index
}

// Column is one table column.
type Column struct {
	Name      string
	Type      string
	PK        bool
	NotNull   bool
	Unique    bool
	Increment bool
	Default   string
	Note      string
}

// Ref is one (possibly expanded) foreign-key edge.
type Ref struct {
	Name      string
	FromTable string
	FromCol   string
	ToTable   string
	ToCol     string
	Rel       string // >, <, -, <>
	OnDelete  string
	OnUpdate  string
}

// Symbol returns the DBML operator.
func (r *Ref) Symbol() string { return r.Rel }

// Label returns a human-readable cardinality in Chinese.
func (r *Ref) Label() string {
	switch r.Rel {
	case ">":
		return "多对一"
	case "<":
		return "一对多"
	case "-":
		return "一对一"
	case "<>":
		return "多对多"
	default:
		return r.Rel
	}
}

// Index is one index definition.
type Index struct {
	Columns []string
	PK      bool
	Unique  bool
	Name    string
	Type    string
}

// Enum is one DBML enum.
type Enum struct {
	Name   string
	Values []EnumValue
}

// EnumValue is one enum value plus its optional note.
type EnumValue struct {
	Name string
	Note string
}

// Group is one TableGroup.
type Group struct {
	Name   string
	Color  string
	Tables []string
}

// FindTable looks a table up by full name, then by its last dotted segment.
func (s *Schema) FindTable(name string) *Table {
	for _, t := range s.Tables {
		if t.Name == name {
			return t
		}
	}
	short := lastSegment(name)
	for _, t := range s.Tables {
		if lastSegment(t.Name) == short {
			return t
		}
	}
	return nil
}

// Column returns the named column or nil.
func (t *Table) Column(name string) *Column {
	for _, c := range t.Columns {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// DisplayName returns the alias when present, otherwise the table name.
func (t *Table) DisplayName() string {
	if t.Alias != "" {
		return t.Alias
	}
	return t.Name
}

// Stats summarizes a schema for the page header.
type Stats struct {
	Tables  int `json:"tables"`
	Columns int `json:"columns"`
	Refs    int `json:"refs"`
	Enums   int `json:"enums"`
	Groups  int `json:"groups"`
}

// Stats computes the header counters.
func (s *Schema) Stats() Stats {
	st := Stats{Tables: len(s.Tables), Refs: len(s.Refs), Enums: len(s.Enums), Groups: len(s.Groups)}
	for _, t := range s.Tables {
		st.Columns += len(t.Columns)
	}
	return st
}

func lastSegment(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}
