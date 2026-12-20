package search

import (
	"errors"
	"strings"

	"yanta/internal/logger"
)

var ErrOnlyNegatedTerms = errors.New("search needs at least one term that is not negated")

func (q *Query) ToFTS5() (string, error) {
	logger.Debug("converting query to fts5")

	if q == nil || q.Expression == nil {
		logger.Debug("query or expression is nil, returning wildcard match")
		return `"*"`, nil
	}

	result, err := q.Expression.toFTS5("")
	if err != nil {
		return "", err
	}
	logger.Debugf("query converted to fts5 successfully result=%s", result)
	return result, nil
}

// ToFTS5Journal converts the query to FTS5 format for the journal table.
// The journal table has columns: content, tags (indexed), project_alias, date, entry_id (unindexed).
// This method searches in the content column only.
func (q *Query) ToFTS5Journal() string {
	logger.Debug("converting query to fts5 for journal")

	if q == nil || q.Expression == nil {
		logger.Debug("query or expression is nil, returning wildcard match")
		return `"*"`
	}

	result := q.Expression.toFTS5Journal()
	logger.Debugf("query converted to fts5 for journal successfully result=%s", result)
	return result
}

func (o *OrExpression) toFTS5Journal() string {
	if len(o.And) == 0 {
		return `"*"`
	}

	var orParts []string
	for _, andExpr := range o.And {
		if part := convertItemsJournal(andExpr.Items); part != "" {
			orParts = append(orParts, part)
		}
	}

	if len(orParts) == 0 {
		return `"*"`
	}

	if len(orParts) == 1 {
		return orParts[0]
	}

	var result strings.Builder
	for i, part := range orParts {
		if i > 0 {
			result.WriteString(" OR ")
		}
		if needsParens(part) {
			result.WriteString("(")
			result.WriteString(part)
			result.WriteString(")")
		} else {
			result.WriteString(part)
		}
	}

	return result.String()
}

// convertItemsJournal converts items to FTS5 for journal table (content column only)
func convertItemsJournal(items []*Item) string {
	if len(items) == 0 {
		return ""
	}

	var pos, neg []string

	for _, item := range items {
		if item.Filter != nil {
			key := strings.ToLower(item.Filter.Key)

			// Skip project/tag/in/title/body filters for journal search
			if key == "project" || key == "tag" || key == "in" || key == "title" || key == "body" {
				continue
			}

			if item.Filter.Value == nil || *item.Filter.Value == "" {
				continue
			}

			// Treat other filters as search terms
			if quoted := ftsString(item.Filter.Key + ":" + *item.Filter.Value); quoted != "" {
				pos = append(pos, quoted)
			}
		} else if item.Term != nil {
			quoted := ftsString(item.Term.Value())
			if quoted == "" {
				continue
			}
			if item.Term.Negated {
				neg = append(neg, quoted)
			} else {
				pos = append(pos, quoted)
			}
		}
	}

	// A branch whose positives were all title/body-scoped cannot match a journal entry
	if len(pos) == 0 {
		return ""
	}

	return joinClauses(pos, neg)
}

func (o *OrExpression) toFTS5(scope string) (string, error) {
	logger.Debugf("converting or expression to fts5 scope=%s andCount=%d", scope, len(o.And))

	if len(o.And) == 0 {
		logger.Debug("no and expressions found, returning wildcard match")
		return `"*"`, nil
	}

	var commonFilters []*Item
	inheritedScope := scope

	if len(o.And) > 1 {
		logger.Debug("multiple and expressions found, extracting common filters")
		hasTerms := false
		var leadingFilters []*Item

		for _, item := range o.And[0].Items {
			if item.Filter != nil {
				key := strings.ToLower(item.Filter.Key)
				if key == "project" || key == "tag" {
					if !hasTerms {
						leadingFilters = append(leadingFilters, item)
						var valStr string
						if item.Filter.Value != nil {
							valStr = *item.Filter.Value
						}
						logger.Debugf("added leading filter key=%s value=%s", key, valStr)
					}
				} else if key == "in" {
					if !hasTerms && item.Filter.Value != nil {
						scopeVal := strings.ToLower(*item.Filter.Value)
						if scopeVal == "title" || scopeVal == "body" {
							inheritedScope = scopeVal
							logger.Debugf("inherited scope changed to %s", inheritedScope)
						}
					}
				} else {
					break
				}
			} else {
				hasTerms = true
				break
			}
		}

		if hasTerms {
			commonFilters = leadingFilters
			logger.Debugf("using %d common filters", len(commonFilters))
		}
	}

	var orParts []string
	for i, andExpr := range o.And {
		logger.Debugf("processing and expression %d/%d", i+1, len(o.And))
		var items []*Item

		if len(commonFilters) > 0 {
			items = append(items, commonFilters...)
			logger.Debugf("added %d common filters to branch", len(commonFilters))
		}

		startIdx := 0
		if i == 0 {
			if len(commonFilters) > 0 {
				startIdx = len(commonFilters)
				logger.Debugf("first branch: skipping %d common filters", len(commonFilters))
			}
			if inheritedScope != scope {
				for j, item := range andExpr.Items {
					if item.Filter != nil && strings.ToLower(item.Filter.Key) == "in" {
						startIdx = j + 1
						logger.Debugf("first branch: skipping scope filter at index %d", j)
						break
					}
				}
			}
		}

		items = append(items, andExpr.Items[startIdx:]...)
		logger.Debugf("processing %d items for branch with scope=%s", len(items), inheritedScope)

		part, err := convertItems(items, inheritedScope)
		if err != nil {
			return "", err
		}
		if part != "" {
			orParts = append(orParts, part)
			logger.Debugf("branch converted successfully part=%s", part)
		} else {
			logger.Debug("branch resulted in empty part, skipping")
		}
	}

	if len(orParts) == 0 {
		logger.Debug("no valid parts generated, returning wildcard match")
		return `"*"`, nil
	}

	if len(orParts) == 1 {
		logger.Debugf("single part generated, returning directly part=%s", orParts[0])
		return orParts[0], nil
	}

	logger.Debugf("joining %d parts with OR", len(orParts))
	var result strings.Builder
	for i, part := range orParts {
		if i > 0 {
			result.WriteString(" OR ")
		}
		if needsParens(part) {
			result.WriteString("(")
			result.WriteString(part)
			result.WriteString(")")
			logger.Debugf("wrapped part %d in parentheses", i+1)
		} else {
			result.WriteString(part)
		}
	}

	finalResult := result.String()
	logger.Debugf("or expression converted to fts5 successfully result=%s", finalResult)
	return finalResult, nil
}

// convertItems converts a list of items to FTS5, tracking scope
func convertItems(items []*Item, initialScope string) (string, error) {
	var pos, neg []string
	scope := initialScope // "", "title", or "body"

	scoped := func(quoted string) string {
		switch scope {
		case "title":
			return ftsCol("title", quoted)
		case "body":
			return ftsCol("body", quoted)
		default:
			return ftsCol("{title headings body code}", quoted)
		}
	}

	for _, item := range items {
		if item.Filter != nil {
			key := strings.ToLower(item.Filter.Key)

			if item.Filter.Value == nil || *item.Filter.Value == "" {
				continue
			}

			val := *item.Filter.Value

			switch key {
			case "project", "tag":
				continue
			case "in":
				scopeVal := strings.ToLower(val)
				if scopeVal == "title" || scopeVal == "body" {
					scope = scopeVal
				}
			case "title", "body":
				if quoted := ftsString(val); quoted != "" {
					pos = append(pos, ftsCol(key, quoted))
				}
			default:
				if quoted := ftsString(item.Filter.Key + ":" + val); quoted != "" {
					pos = append(pos, scoped(quoted))
				}
			}
		} else if item.Term != nil {
			quoted := ftsString(item.Term.Value())
			if quoted == "" {
				continue
			}
			if item.Term.Negated {
				neg = append(neg, scoped(quoted))
			} else {
				pos = append(pos, scoped(quoted))
			}
		}
	}

	if len(pos) == 0 && len(neg) > 0 {
		return "", ErrOnlyNegatedTerms
	}

	return joinClauses(pos, neg), nil
}

// joinClauses emits FTS5's binary NOT after the positives: "a AND b NOT c NOT d".
func joinClauses(pos, neg []string) string {
	var b strings.Builder
	b.WriteString(strings.Join(pos, " AND "))
	for _, n := range neg {
		b.WriteString(" NOT ")
		b.WriteString(n)
	}
	return b.String()
}

func needsParens(s string) bool {
	return strings.Contains(s, " AND ") || strings.Contains(s, " NOT ")
}

func ftsCol(col, val string) string {
	return col + ":" + val
}

// ftsString quotes term as an FTS5 string so no character is read as syntax.
// A trailing * stays outside the quotes as the prefix marker.
func ftsString(term string) string {
	prefix := strings.HasSuffix(term, "*")
	term = strings.TrimSuffix(term, "*")
	if term == "" {
		return ""
	}
	quoted := `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
	if prefix {
		quoted += "*"
	}
	return quoted
}
