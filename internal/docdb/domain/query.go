package domain

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strings"
)

const (
	MaxQueryDepth      = 6
	MaxQueryClauses    = 64
	MaxQuerySortCount  = 4
	MaxQueryInItems    = 100
	DefaultQueryLimit  = 50
	MaxQueryLimit      = 200
	MaxQueryOffset     = 10_000
	MaxQueryWhereBytes = 32 << 10
	MaxQueryValueBytes = 4096
	MaxQueryNumberLen  = 32
	MaxQueryValueDepth = 6
)

var fieldSegmentRe = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,63}$`)

// SortField specifies one ordering clause in a DocumentDB query.
type SortField struct {
	Field string `json:"field"`
	Dir   string `json:"dir,omitempty"`  // "asc" | "desc"
	Type  string `json:"type,omitempty"` // "text" | "number" | "boolean" | "date"
}

// QuerySpec describes a structured, parameterized DocumentDB query.
type QuerySpec struct {
	Where  json.RawMessage `json:"where,omitempty"`
	Sort   []SortField     `json:"sort,omitempty"`
	Limit  int             `json:"limit,omitempty"`
	Offset int             `json:"offset,omitempty"`
}

// QueryResult holds the matched documents and total matching count.
type QueryResult struct {
	Items []Document
	Total int64
}

// IsSystemField returns true for top-level document metadata columns.
func IsSystemField(field string) bool {
	switch field {
	case "id", "version", "created_at", "updated_at":
		return true
	default:
		return false
	}
}

// ValidateFieldPath validates a dot-delimited JSONB/system field path (1..6 safe segments).
func ValidateFieldPath(path string) ([]string, error) {
	if path == "" || len(path) > 256 {
		return nil, ErrInvalidQuery
	}
	parts := strings.Split(path, ".")
	if len(parts) == 0 || len(parts) > 6 {
		return nil, ErrInvalidQuery
	}
	for _, seg := range parts {
		if !fieldSegmentRe.MatchString(seg) {
			return nil, ErrInvalidQuery
		}
	}
	return parts, nil
}

// NormalizeQuery validates and normalizes a QuerySpec (where AST, sort fields, limit/offset).
func NormalizeQuery(q QuerySpec) (QuerySpec, error) {
	if q.Limit <= 0 {
		q.Limit = DefaultQueryLimit
	}
	if q.Limit > MaxQueryLimit {
		q.Limit = MaxQueryLimit
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	if q.Offset > MaxQueryOffset {
		return QuerySpec{}, ErrInvalidQuery
	}

	if len(q.Sort) > MaxQuerySortCount {
		return QuerySpec{}, ErrInvalidQuery
	}
	normSort := make([]SortField, 0, len(q.Sort))
	for _, sf := range q.Sort {
		if _, err := ValidateFieldPath(sf.Field); err != nil {
			return QuerySpec{}, err
		}
		dir := strings.ToLower(strings.TrimSpace(sf.Dir))
		if dir == "" {
			dir = "asc"
		}
		if dir != "asc" && dir != "desc" {
			return QuerySpec{}, ErrInvalidQuery
		}
		typ := strings.ToLower(strings.TrimSpace(sf.Type))
		if typ == "" {
			typ = "text"
		}
		switch typ {
		case "text", "number", "boolean", "date":
		default:
			return QuerySpec{}, ErrInvalidQuery
		}
		normSort = append(normSort, SortField{Field: sf.Field, Dir: dir, Type: typ})
	}
	q.Sort = normSort

	trimmedWhere := bytes.TrimSpace(q.Where)
	if len(trimmedWhere) > MaxQueryWhereBytes {
		return QuerySpec{}, ErrInvalidQuery
	}
	if len(trimmedWhere) > 0 && string(trimmedWhere) != "null" {
		var obj map[string]any
		dec := json.NewDecoder(bytes.NewReader(trimmedWhere))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil || obj == nil {
			return QuerySpec{}, ErrInvalidQuery
		}
		clauses := 0
		if err := validateWhereObject(obj, 0, &clauses); err != nil {
			return QuerySpec{}, err
		}
		q.Where = trimmedWhere
	} else {
		q.Where = nil
	}

	return q, nil
}

func validateWhereObject(obj map[string]any, depth int, clauses *int) error {
	if depth > MaxQueryDepth {
		return ErrInvalidQuery
	}
	for k, v := range obj {
		*clauses++
		if *clauses > MaxQueryClauses {
			return ErrInvalidQuery
		}
		switch k {
		case "$and", "$or":
			arr, ok := v.([]any)
			if !ok || len(arr) == 0 || len(arr) > 32 {
				return ErrInvalidQuery
			}
			for _, item := range arr {
				sub, ok := item.(map[string]any)
				if !ok || len(sub) == 0 {
					return ErrInvalidQuery
				}
				if err := validateWhereObject(sub, depth+1, clauses); err != nil {
					return err
				}
			}
		case "$not":
			sub, ok := v.(map[string]any)
			if !ok || len(sub) == 0 {
				return ErrInvalidQuery
			}
			if err := validateWhereObject(sub, depth+1, clauses); err != nil {
				return err
			}
		default:
			if strings.HasPrefix(k, "$") {
				return ErrInvalidQuery
			}
			if _, err := ValidateFieldPath(k); err != nil {
				return err
			}
			if opMap, isOp := isOperatorMap(v); isOp {
				if err := validateOperators(opMap, clauses); err != nil {
					return err
				}
			} else if err := validateOperandValue(v, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func isOperatorMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return nil, false
	}
	for k := range m {
		if strings.HasPrefix(k, "$") {
			return m, true
		}
	}
	return nil, false
}

func validateOperators(ops map[string]any, clauses *int) error {
	for op, val := range ops {
		*clauses++
		if *clauses > MaxQueryClauses {
			return ErrInvalidQuery
		}
		switch op {
		case "$eq", "$ne", "$gt", "$gte", "$lt", "$lte":
			// Allow string, number, bool, or nil (for $eq/$ne)
			if val == nil && op != "$eq" && op != "$ne" {
				return ErrInvalidQuery
			}
			if err := validateScalarOperand(val, true); err != nil {
				return err
			}
		case "$in", "$nin":
			arr, ok := val.([]any)
			if !ok || len(arr) > MaxQueryInItems {
				return ErrInvalidQuery
			}
			for _, item := range arr {
				if err := validateScalarOperand(item, false); err != nil {
					return err
				}
			}
		case "$contains":
			// Allows bounded string, number, bool, array, or object
			if val == nil {
				return ErrInvalidQuery
			}
			if err := validateOperandValue(val, 0); err != nil {
				return err
			}
		case "$icontains", "$prefix":
			s, ok := val.(string)
			if !ok || len(s) > 256 {
				return ErrInvalidQuery
			}
		case "$exists":
			if _, ok := val.(bool); !ok {
				return ErrInvalidQuery
			}
		default:
			return ErrInvalidQuery
		}
	}
	return nil
}

func validateScalarOperand(val any, allowNil bool) error {
	switch v := val.(type) {
	case nil:
		if !allowNil {
			return ErrInvalidQuery
		}
		return nil
	case bool:
		return nil
	case string:
		if len(v) > MaxQueryValueBytes {
			return ErrInvalidQuery
		}
		return nil
	case json.Number:
		s := string(v)
		if len(s) == 0 || len(s) > MaxQueryNumberLen {
			return ErrInvalidQuery
		}
		f, err := v.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return ErrInvalidQuery
		}
		return nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return ErrInvalidQuery
		}
		return nil
	default:
		return ErrInvalidQuery
	}
}

func validateOperandValue(val any, depth int) error {
	if depth > MaxQueryValueDepth {
		return ErrInvalidQuery
	}
	switch v := val.(type) {
	case nil, bool, string, json.Number, float64:
		return validateScalarOperand(v, true)
	case []any:
		if len(v) > MaxQueryInItems {
			return ErrInvalidQuery
		}
		for _, item := range v {
			if err := validateOperandValue(item, depth+1); err != nil {
				return err
			}
		}
	case map[string]any:
		if len(v) > MaxQueryClauses {
			return ErrInvalidQuery
		}
		for k, item := range v {
			if len(k) > 256 {
				return ErrInvalidQuery
			}
			if err := validateOperandValue(item, depth+1); err != nil {
				return err
			}
		}
	default:
		return ErrInvalidQuery
	}
	if depth == 0 {
		raw, err := json.Marshal(val)
		if err != nil || len(raw) > MaxQueryValueBytes {
			return ErrInvalidQuery
		}
	}
	return nil
}
