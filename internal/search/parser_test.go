package search

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantFTS5 string
		wantErr  bool
	}{
		// === Basic Terms ===
		{
			name:     "simple term",
			input:    "meeting",
			wantFTS5: `{title headings body code}:"meeting"`,
		},
		{
			name:     "multiple terms implicit AND",
			input:    "project timeline",
			wantFTS5: `{title headings body code}:"project" AND {title headings body code}:"timeline"`,
		},
		{
			name:     "exact phrase",
			input:    `"pull request"`,
			wantFTS5: `{title headings body code}:"pull request"`,
		},
		{
			name:     "prefix search",
			input:    "cook*",
			wantFTS5: `{title headings body code}:"cook"*`,
		},

		// === Filters ===
		{
			name:     "project filter",
			input:    "project:work",
			wantFTS5: `"*"`,
		},
		{
			name:     "tag filter with #",
			input:    "tag:#meeting",
			wantFTS5: `"*"`,
		},
		{
			name:     "tag filter without #",
			input:    "tag:meeting",
			wantFTS5: `"*"`,
		},
		{
			name:     "multiple tags",
			input:    "tag:#code tag:#review",
			wantFTS5: `"*"`,
		},
		{
			name:     "mixed filters and terms",
			input:    "project:test tag:#design architecture",
			wantFTS5: `{title headings body code}:"architecture"`,
		},

		// === Scope Filters ===
		{
			name:     "in title scope",
			input:    "in:title Notes",
			wantFTS5: `title:"Notes"`,
		},
		{
			name:     "in body scope",
			input:    "in:body authentication",
			wantFTS5: `body:"authentication"`,
		},
		{
			name:     "scope with multiple terms",
			input:    "in:title API security",
			wantFTS5: `title:"API" AND title:"security"`,
		},
		{
			name:     "direct title filter",
			input:    "title:Kickoff",
			wantFTS5: `title:"Kickoff"`,
		},
		{
			name:     "direct body filter",
			input:    "body:meeting",
			wantFTS5: `body:"meeting"`,
		},

		// === Negation ===
		{
			name:     "negation with term",
			input:    "project -work",
			wantFTS5: `{title headings body code}:"project" NOT {title headings body code}:"work"`,
		},
		{
			name:     "multiple negations",
			input:    "Go -Java -Python",
			wantFTS5: `{title headings body code}:"Go" NOT {title headings body code}:"Java" NOT {title headings body code}:"Python"`,
		},

		// === OR Operator ===
		{
			name:     "simple OR",
			input:    "Go OR JavaScript",
			wantFTS5: `{title headings body code}:"Go" OR {title headings body code}:"JavaScript"`,
		},
		{
			name:     "OR with phrases",
			input:    `"pull request" OR "merge request"`,
			wantFTS5: `{title headings body code}:"pull request" OR {title headings body code}:"merge request"`,
		},
		{
			name:     "multiple OR",
			input:    "Go OR JavaScript OR Python",
			wantFTS5: `{title headings body code}:"Go" OR {title headings body code}:"JavaScript" OR {title headings body code}:"Python"`,
		},

		// === AND Operator ===
		{
			name:     "explicit AND",
			input:    "Go AND JavaScript",
			wantFTS5: `{title headings body code}:"Go" AND {title headings body code}:"JavaScript"`,
		},

		// === Operator Precedence (AND higher than OR) ===
		{
			name:     "OR and AND precedence - A OR B AND C",
			input:    "API OR security AND authentication",
			wantFTS5: `{title headings body code}:"API" OR ({title headings body code}:"security" AND {title headings body code}:"authentication")`,
		},
		{
			name:     "OR and AND precedence - A AND B OR C",
			input:    "API AND security OR authentication",
			wantFTS5: `({title headings body code}:"API" AND {title headings body code}:"security") OR {title headings body code}:"authentication"`,
		},

		// === Operators with Filters ===
		{
			name:     "filter with OR",
			input:    "project:test Go OR JavaScript",
			wantFTS5: `{title headings body code}:"Go" OR {title headings body code}:"JavaScript"`,
		},
		{
			name:     "filter with explicit AND",
			input:    "project:test AND design",
			wantFTS5: `{title headings body code}:"design"`,
		},
		{
			name:     "tag with OR",
			input:    "tag:#urgent OR tag:#important",
			wantFTS5: `"*"`,
		},

		// === Operators with Scope ===
		{
			name:     "scope with OR",
			input:    "in:title API OR SDK",
			wantFTS5: `title:"API" OR title:"SDK"`,
		},
		{
			name:     "scope with AND",
			input:    "in:body security AND authentication",
			wantFTS5: `body:"security" AND body:"authentication"`,
		},

		// === Operators with Negation ===
		{
			name:    "OR with negation",
			input:   "Go OR -JavaScript",
			wantErr: true,
		},
		{
			name:     "AND with negation",
			input:    "Go AND -JavaScript",
			wantFTS5: `{title headings body code}:"Go" NOT {title headings body code}:"JavaScript"`,
		},

		// === Complex Queries ===
		{
			name:     "complex mixed query",
			input:    "project:work tag:#urgent API AND security OR authentication",
			wantFTS5: `({title headings body code}:"API" AND {title headings body code}:"security") OR {title headings body code}:"authentication"`,
		},
		{
			name:     "filter with implicit and explicit AND",
			input:    "project:test design AND review",
			wantFTS5: `{title headings body code}:"design" AND {title headings body code}:"review"`,
		},

		// === Hyphens ===
		{
			name:     "hyphenated word is one term",
			input:    "foo-bar",
			wantFTS5: `{title headings body code}:"foo-bar"`,
		},
		{
			name:     "leading negation",
			input:    "-draft notes",
			wantFTS5: `{title headings body code}:"notes" NOT {title headings body code}:"draft"`,
		},
		{
			name:    "only negation",
			input:   "-draft",
			wantErr: true,
		},

		// === Edge Cases ===
		{
			name:     "empty query",
			input:    "",
			wantFTS5: `"*"`,
		},
		{
			name:     "whitespace only",
			input:    "   ",
			wantFTS5: `"*"`,
		},
		{
			name:     "OR as a search term in project",
			input:    "project:OR",
			wantFTS5: `"*"`,
		},
		{
			name:     "AND as a search term in tag",
			input:    "tag:AND",
			wantFTS5: `"*"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query, err := Parse(tt.input)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			got, err := query.ToFTS5()
			if tt.wantErr {
				if !errors.Is(err, ErrOnlyNegatedTerms) {
					t.Errorf("ToFTS5() error = %v, want ErrOnlyNegatedTerms", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ToFTS5() error = %v", err)
			}
			if got != tt.wantFTS5 {
				t.Errorf("ToFTS5() = %q, want %q", got, tt.wantFTS5)
			}
		})
	}
}

func TestExtractFilters_HyphenatedProject(t *testing.T) {
	query, err := Parse("project:@personal-notes alpha")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	projects, _ := query.ExtractFilters()
	if len(projects) != 1 || projects[0] != "@personal-notes" {
		t.Errorf("ExtractFilters() projects = %v, want [@personal-notes]", projects)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "unclosed quote",
			input: `"unclosed`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.input)
			if err == nil {
				t.Errorf("Parse() expected error for input %q", tt.input)
			}
		})
	}
}

func TestFTSString(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"meeting", `"meeting"`},
		{"kick*", `"kick"*`},
		{`say"hi`, `"say""hi"`},
		{"x=1", `"x=1"`},
		{"a/b", `"a/b"`},
		{"*", ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := ftsString(tt.input); got != tt.expected {
				t.Errorf("ftsString(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}
