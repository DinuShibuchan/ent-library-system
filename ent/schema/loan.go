package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Loan holds the schema definition for the Loan entity.
type Loan struct {
	ent.Schema
}

// Fields of the Loan.
func (Loan) Fields() []ent.Field {
	return []ent.Field{
		field.Time("borrowed_at").
			Default(time.Now),
		field.Time("due_at"),
		field.Time("returned_at").
			Optional().
			Nillable(),
	}
}

// Edges of the Loan.
func (Loan) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("member", Member.Type).
			Ref("loans").
			Unique().
			Required(),
		edge.From("book", Book.Type).
			Ref("loans").
			Unique().
			Required(),
	}
}
