package db

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

type KnowledgeItem struct {
	ItemID   string `json:"item_id"`
	ItemType string `json:"item_type"` // "skill", "invariant", "trajectory"
	Title    string `json:"title"`
	Triggers string `json:"triggers"`
	Content  string `json:"content"`
}

type KnowledgeSearchResult struct {
	ItemID   string  `json:"item_id"`
	ItemType string  `json:"item_type"`
	Title    string  `json:"title"`
	Snippet  string  `json:"snippet"`
	Rank     float64 `json:"rank"`
}

var ftsSpecialChars = regexp.MustCompile(`[^\w\s]`)

// SanitizeFTSQuery removes FTS syntax operators that would cause parse errors from raw user text.
func SanitizeFTSQuery(raw string) string {
	cleaned := ftsSpecialChars.ReplaceAllString(raw, " ")
	tokens := strings.Fields(cleaned)
	if len(tokens) == 0 {
		return ""
	}

	var words []string
	for _, t := range tokens {
		upper := strings.ToUpper(t)
		if upper == "OR" || upper == "AND" || upper == "NOT" {
			continue
		}
		words = append(words, t)
	}
	if len(words) == 0 {
		return ""
	}
	return strings.Join(words, " OR ")
}

func (db *DB) IndexKnowledgeItem(ctx context.Context, item *KnowledgeItem) error {
	_ = db.DeleteKnowledgeItem(ctx, item.ItemID)

	query := `
INSERT INTO knowledge_fts (item_id, item_type, title, triggers, content)
VALUES (?, ?, ?, ?, ?);
`
	_, err := db.DB.ExecContext(ctx, query, item.ItemID, item.ItemType, item.Title, item.Triggers, item.Content)
	return err
}

func (db *DB) DeleteKnowledgeItem(ctx context.Context, itemID string) error {
	query := `DELETE FROM knowledge_fts WHERE item_id = ?;`
	_, err := db.DB.ExecContext(ctx, query, itemID)
	return err
}

func (db *DB) SearchKnowledge(ctx context.Context, queryStr string, limit int) ([]*KnowledgeSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}

	sanitized := SanitizeFTSQuery(queryStr)
	if sanitized == "" {
		return nil, nil
	}

	query := `
SELECT item_id, item_type, title, snippet(knowledge_fts, 4, '[', ']', '...', 12), rank
FROM knowledge_fts
WHERE knowledge_fts MATCH ?
ORDER BY rank
LIMIT ?;
`
	rows, err := db.DB.QueryContext(ctx, query, sanitized, limit)
	if err != nil {
		return nil, fmt.Errorf("FTS search failed for query %q: %w", sanitized, err)
	}
	defer rows.Close()

	var results []*KnowledgeSearchResult
	for rows.Next() {
		var res KnowledgeSearchResult
		var itemID, itemType, title, snippet sql.NullString
		var rank float64

		if err := rows.Scan(&itemID, &itemType, &title, &snippet, &rank); err != nil {
			return nil, err
		}

		res.ItemID = itemID.String
		res.ItemType = itemType.String
		res.Title = title.String
		res.Snippet = snippet.String
		res.Rank = rank
		results = append(results, &res)
	}

	return results, rows.Err()
}
