package postgres

import (
	"fmt"
	"strings"

	"TMC_MVP/internal/infra/postgres/dberror"
)

type scanner interface{ Scan(...any) error }
type parameters struct{ values []any }

func (p *parameters) add(value any) string {
	p.values = append(p.values, value)
	return fmt.Sprintf("$%d", len(p.values))
}
func (p *parameters) scope(column string, all bool, ids []string) string {
	if all {
		return "TRUE"
	}
	if len(ids) == 0 {
		return "FALSE"
	}
	placeholders := make([]string, 0, len(ids))
	for _, id := range ids {
		placeholders = append(placeholders, p.add(id)+"::uuid")
	}
	return column + " IN (" + strings.Join(placeholders, ",") + ")"
}

func translate(err error) error { return dberror.Translate(err) }
