package pgadapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
)

type compiledQuery struct {
	whereSQL   string
	whereArgs  []any
	orderBySQL string
	allArgs    []any // whereArgs + sort path args
}

type sqlBuilder struct {
	args []any
}

func (b *sqlBuilder) bind(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// compileQuery compiles a validated domain.QuerySpec into strictly parameterized
// PostgreSQL SQL. Neither user values nor JSON field names are interpolated.
func compileQuery(collection, owner string, spec domain.QuerySpec) (compiledQuery, error) {
	b := &sqlBuilder{}
	colParam := b.bind(collection)
	whereParts := []string{"collection = " + colParam}
	if owner != "" {
		whereParts = append(whereParts, "created_by = "+b.bind(owner))
	}

	if len(spec.Where) > 0 {
		var obj map[string]any
		dec := json.NewDecoder(bytes.NewReader(spec.Where))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil {
			return compiledQuery{}, domain.ErrInvalidQuery
		}
		if len(obj) > 0 {
			expr, err := b.compileWhereObject(obj)
			if err != nil {
				return compiledQuery{}, err
			}
			if expr != "" {
				whereParts = append(whereParts, expr)
			}
		}
	}

	whereSQL := strings.Join(whereParts, " AND ")
	whereArgs := make([]any, len(b.args))
	copy(whereArgs, b.args)

	orderParts := make([]string, 0, len(spec.Sort)+2)
	for _, sf := range spec.Sort {
		expr, err := b.compileSortField(sf)
		if err != nil {
			return compiledQuery{}, err
		}
		orderParts = append(orderParts, expr)
	}
	orderParts = append(orderParts, "updated_at DESC", "id ASC")

	return compiledQuery{
		whereSQL:   whereSQL,
		whereArgs:  whereArgs,
		orderBySQL: strings.Join(orderParts, ", "),
		allArgs:    b.args,
	}, nil
}

func (b *sqlBuilder) compileWhereObject(obj map[string]any) (string, error) {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := obj[k]
		switch k {
		case "$and", "$or":
			arr, ok := v.([]any)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			subParts := make([]string, 0, len(arr))
			for _, item := range arr {
				subObj, ok := item.(map[string]any)
				if !ok {
					return "", domain.ErrInvalidQuery
				}
				subExpr, err := b.compileWhereObject(subObj)
				if err != nil {
					return "", err
				}
				if subExpr != "" {
					subParts = append(subParts, "("+subExpr+")")
				}
			}
			if len(subParts) > 0 {
				joiner := " AND "
				if k == "$or" {
					joiner = " OR "
				}
				parts = append(parts, "("+strings.Join(subParts, joiner)+")")
			}
		case "$not":
			subObj, ok := v.(map[string]any)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			subExpr, err := b.compileWhereObject(subObj)
			if err != nil {
				return "", err
			}
			if subExpr != "" {
				parts = append(parts, "NOT ("+subExpr+")")
			}
		default:
			expr, err := b.compileFieldCondition(k, v)
			if err != nil {
				return "", err
			}
			parts = append(parts, expr)
		}
	}
	return strings.Join(parts, " AND "), nil
}

func (b *sqlBuilder) compileFieldCondition(field string, val any) (string, error) {
	segs, err := domain.ValidateFieldPath(field)
	if err != nil {
		return "", err
	}

	if opMap, isOp := asOperatorMap(val); isOp {
		ops := make([]string, 0, len(opMap))
		for op := range opMap {
			ops = append(ops, op)
		}
		sort.Strings(ops)

		parts := make([]string, 0, len(ops))
		for _, op := range ops {
			expr, err := b.compileOperator(field, segs, op, opMap[op])
			if err != nil {
				return "", err
			}
			parts = append(parts, expr)
		}
		return strings.Join(parts, " AND "), nil
	}

	// Implicit equality or nested JSON object match
	if m, isMap := val.(map[string]any); isMap {
		if domain.IsSystemField(field) {
			return "", domain.ErrInvalidQuery
		}
		raw, err := json.Marshal(m)
		if err != nil {
			return "", domain.ErrInvalidQuery
		}
		p := b.bind(segs)
		v := b.bind(string(raw))
		return fmt.Sprintf("(data #> %s::text[]) @> %s::jsonb", p, v), nil
	}
	if arr, isArr := val.([]any); isArr {
		if domain.IsSystemField(field) {
			return "", domain.ErrInvalidQuery
		}
		raw, err := json.Marshal(arr)
		if err != nil {
			return "", domain.ErrInvalidQuery
		}
		p := b.bind(segs)
		v := b.bind(string(raw))
		return fmt.Sprintf("(data #> %s::text[]) @> %s::jsonb", p, v), nil
	}
	return b.compileOperator(field, segs, "$eq", val)
}

func asOperatorMap(v any) (map[string]any, bool) {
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

func (b *sqlBuilder) compileOperator(field string, segs []string, op string, val any) (string, error) {
	if domain.IsSystemField(field) {
		return b.compileSystemOperator(field, op, val)
	}
	return b.compileJSONOperator(segs, op, val)
}

func (b *sqlBuilder) compileSystemOperator(field, op string, val any) (string, error) {
	switch field {
	case "id":
		switch op {
		case "$eq", "$ne", "$gt", "$gte", "$lt", "$lte":
			s, ok := val.(string)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			return fmt.Sprintf("id %s %s", sqlCmpOp(op), b.bind(s)), nil
		case "$in", "$nin":
			arr, err := toStringSlice(val)
			if err != nil {
				return "", err
			}
			p := b.bind(arr)
			if op == "$nin" {
				return fmt.Sprintf("NOT (id = ANY(%s::text[]))", p), nil
			}
			return fmt.Sprintf("id = ANY(%s::text[])", p), nil
		case "$contains", "$icontains":
			s, ok := val.(string)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			likeOp := "LIKE"
			if op == "$icontains" {
				likeOp = "ILIKE"
			}
			return fmt.Sprintf(`id %s %s ESCAPE '\'`, likeOp, b.bind("%"+escapeLike(s)+"%")), nil
		case "$prefix":
			s, ok := val.(string)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			return fmt.Sprintf(`id ILIKE %s ESCAPE '\'`, b.bind(escapeLike(s)+"%")), nil
		case "$exists":
			ex, ok := val.(bool)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			if ex {
				return "TRUE", nil
			}
			return "FALSE", nil
		default:
			return "", domain.ErrInvalidQuery
		}

	case "version":
		switch op {
		case "$eq", "$ne", "$gt", "$gte", "$lt", "$lte":
			n, err := toInt64(val)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("version %s %s", sqlCmpOp(op), b.bind(n)), nil
		case "$in", "$nin":
			arr, err := toInt64Slice(val)
			if err != nil {
				return "", err
			}
			p := b.bind(arr)
			if op == "$nin" {
				return fmt.Sprintf("NOT (version = ANY(%s::bigint[]))", p), nil
			}
			return fmt.Sprintf("version = ANY(%s::bigint[])", p), nil
		case "$exists":
			ex, ok := val.(bool)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			if ex {
				return "TRUE", nil
			}
			return "FALSE", nil
		default:
			return "", domain.ErrInvalidQuery
		}

	case "created_at", "updated_at":
		switch op {
		case "$eq", "$ne", "$gt", "$gte", "$lt", "$lte":
			ts, err := toTime(val)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%s %s %s", field, sqlCmpOp(op), b.bind(ts)), nil
		case "$exists":
			ex, ok := val.(bool)
			if !ok {
				return "", domain.ErrInvalidQuery
			}
			if ex {
				return "TRUE", nil
			}
			return "FALSE", nil
		default:
			return "", domain.ErrInvalidQuery
		}
	}
	return "", domain.ErrInvalidQuery
}

func (b *sqlBuilder) compileJSONOperator(segs []string, op string, val any) (string, error) {
	switch op {
	case "$exists":
		ex, ok := val.(bool)
		if !ok {
			return "", domain.ErrInvalidQuery
		}
		p := b.bind(segs)
		if ex {
			return fmt.Sprintf("(data #> %s::text[]) IS NOT NULL", p), nil
		}
		return fmt.Sprintf("(data #> %s::text[]) IS NULL", p), nil

	case "$eq", "$ne":
		if val == nil {
			p := b.bind(segs)
			if op == "$eq" {
				return fmt.Sprintf("((data #> %s::text[]) IS NULL OR jsonb_typeof(data #> %s::text[]) = 'null')", p, p), nil
			}
			return fmt.Sprintf("((data #> %s::text[]) IS NOT NULL AND jsonb_typeof(data #> %s::text[]) <> 'null')", p, p), nil
		}
		switch typed := val.(type) {
		case json.Number:
			p := b.bind(segs)
			v := b.bind(typed.String())
			if op == "$eq" {
				return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'number' THEN (data #>> %s::text[])::numeric = %s::numeric ELSE FALSE END)", p, p, v), nil
			}
			return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'number' THEN (data #>> %s::text[])::numeric <> %s::numeric ELSE TRUE END)", p, p, v), nil
		case float64:
			p := b.bind(segs)
			v := b.bind(strconv.FormatFloat(typed, 'f', -1, 64))
			if op == "$eq" {
				return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'number' THEN (data #>> %s::text[])::numeric = %s::numeric ELSE FALSE END)", p, p, v), nil
			}
			return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'number' THEN (data #>> %s::text[])::numeric <> %s::numeric ELSE TRUE END)", p, p, v), nil
		case bool:
			p := b.bind(segs)
			v := b.bind(typed)
			if op == "$eq" {
				return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'boolean' THEN (data #>> %s::text[])::boolean = %s::boolean ELSE FALSE END)", p, p, v), nil
			}
			return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'boolean' THEN (data #>> %s::text[])::boolean <> %s::boolean ELSE TRUE END)", p, p, v), nil
		case string:
			p := b.bind(segs)
			v := b.bind(typed)
			if op == "$eq" {
				return fmt.Sprintf("(jsonb_typeof(data #> %s::text[]) = 'string' AND (data #>> %s::text[]) = %s)", p, p, v), nil
			}
			return fmt.Sprintf("(jsonb_typeof(data #> %s::text[]) IS DISTINCT FROM 'string' OR (data #>> %s::text[]) <> %s)", p, p, v), nil
		default:
			return "", domain.ErrInvalidQuery
		}

	case "$gt", "$gte", "$lt", "$lte":
		cmp := sqlCmpOp(op)
		switch typed := val.(type) {
		case json.Number:
			p := b.bind(segs)
			v := b.bind(typed.String())
			return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'number' THEN (data #>> %s::text[])::numeric %s %s::numeric ELSE FALSE END)", p, p, cmp, v), nil
		case float64:
			p := b.bind(segs)
			v := b.bind(strconv.FormatFloat(typed, 'f', -1, 64))
			return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'number' THEN (data #>> %s::text[])::numeric %s %s::numeric ELSE FALSE END)", p, p, cmp, v), nil
		case string:
			p := b.bind(segs)
			v := b.bind(typed)
			return fmt.Sprintf("(jsonb_typeof(data #> %s::text[]) = 'string' AND (data #>> %s::text[]) %s %s)", p, p, cmp, v), nil
		default:
			return "", domain.ErrInvalidQuery
		}

	case "$in", "$nin":
		arr, ok := val.([]any)
		if !ok {
			return "", domain.ErrInvalidQuery
		}
		if len(arr) == 0 {
			if op == "$in" {
				return "FALSE", nil
			}
			return "TRUE", nil
		}
		// Match against JSONB scalar equality via JSONB array containment:
		// data #> path is contained in the candidate JSON array: jsonb_arr @> jsonb_build_array(data #> path)
		rawArr, err := json.Marshal(arr)
		if err != nil {
			return "", domain.ErrInvalidQuery
		}
		p := b.bind(segs)
		v := b.bind(string(rawArr))
		if op == "$in" {
			return fmt.Sprintf("((data #> %s::text[]) IS NOT NULL AND (%s::jsonb @> jsonb_build_array(data #> %s::text[])))", p, v, p), nil
		}
		return fmt.Sprintf("((data #> %s::text[]) IS NULL OR NOT (%s::jsonb @> jsonb_build_array(data #> %s::text[])))", p, v, p), nil

	case "$contains":
		p := b.bind(segs)
		if s, ok := val.(string); ok {
			rawArr, _ := json.Marshal([]string{s})
			vArr := b.bind(string(rawArr))
			vStr := b.bind(s)
			return fmt.Sprintf(
				"((jsonb_typeof(data #> %s::text[]) = 'array' AND (data #> %s::text[]) @> %s::jsonb) OR (jsonb_typeof(data #> %s::text[]) = 'string' AND position(%s IN (data #>> %s::text[])) > 0))",
				p, p, vArr, p, vStr, p,
			), nil
		}
		// For numbers/booleans, check array containment [val]; for arrays/objects check direct JSONB @>.
		target := val
		switch val.(type) {
		case json.Number, float64, bool:
			target = []any{val}
		}
		raw, err := json.Marshal(target)
		if err != nil {
			return "", domain.ErrInvalidQuery
		}
		v := b.bind(string(raw))
		return fmt.Sprintf("((data #> %s::text[]) @> %s::jsonb)", p, v), nil

	case "$icontains":
		s, ok := val.(string)
		if !ok {
			return "", domain.ErrInvalidQuery
		}
		p := b.bind(segs)
		pat := b.bind("%" + escapeLike(s) + "%")
		return fmt.Sprintf(
			"((jsonb_typeof(data #> %s::text[]) = 'string' AND (data #>> %s::text[]) ILIKE %s ESCAPE '\\') OR (jsonb_typeof(data #> %s::text[]) = 'array' AND EXISTS (SELECT 1 FROM jsonb_array_elements_text(data #> %s::text[]) AS elem WHERE elem ILIKE %s ESCAPE '\\')))",
			p, p, pat, p, p, pat,
		), nil

	case "$prefix":
		s, ok := val.(string)
		if !ok {
			return "", domain.ErrInvalidQuery
		}
		p := b.bind(segs)
		pat := b.bind(escapeLike(s) + "%")
		return fmt.Sprintf(`(jsonb_typeof(data #> %s::text[]) = 'string' AND (data #>> %s::text[]) ILIKE %s ESCAPE '\')`, p, p, pat), nil

	default:
		return "", domain.ErrInvalidQuery
	}
}

func (b *sqlBuilder) compileSortField(sf domain.SortField) (string, error) {
	dir := "ASC"
	if sf.Dir == "desc" {
		dir = "DESC"
	}
	if domain.IsSystemField(sf.Field) {
		return sf.Field + " " + dir, nil
	}
	segs, err := domain.ValidateFieldPath(sf.Field)
	if err != nil {
		return "", err
	}
	p := b.bind(segs)
	switch sf.Type {
	case "number":
		return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'number' THEN (data #>> %s::text[])::numeric ELSE NULL END) %s NULLS LAST", p, p, dir), nil
	case "boolean":
		return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'boolean' THEN (data #>> %s::text[])::boolean ELSE NULL END) %s NULLS LAST", p, p, dir), nil
	case "date":
		return fmt.Sprintf("(CASE WHEN jsonb_typeof(data #> %s::text[]) = 'string' AND (data #>> %s::text[]) ~ '^\\d{4}-\\d{2}-\\d{2}' THEN (data #>> %s::text[]) ELSE NULL END) %s NULLS LAST", p, p, p, dir), nil
	default:
		return fmt.Sprintf("(data #>> %s::text[]) %s NULLS LAST", p, dir), nil
	}
}

func sqlCmpOp(op string) string {
	switch op {
	case "$eq":
		return "="
	case "$ne":
		return "<>"
	case "$gt":
		return ">"
	case "$gte":
		return ">="
	case "$lt":
		return "<"
	case "$lte":
		return "<="
	default:
		return "="
	}
}

func toStringSlice(v any) ([]string, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, domain.ErrInvalidQuery
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			return nil, domain.ErrInvalidQuery
		}
		out = append(out, s)
	}
	return out, nil
}

func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, domain.ErrInvalidQuery
		}
		return i, nil
	case float64:
		return int64(n), nil
	default:
		return 0, domain.ErrInvalidQuery
	}
}

func toInt64Slice(v any) ([]int64, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, domain.ErrInvalidQuery
	}
	out := make([]int64, 0, len(arr))
	for _, item := range arr {
		n, err := toInt64(item)
		if err != nil {
			return nil, domain.ErrInvalidQuery
		}
		out = append(out, n)
	}
	return out, nil
}

func toTime(v any) (time.Time, error) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, domain.ErrInvalidQuery
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	return time.Time{}, domain.ErrInvalidQuery
}
