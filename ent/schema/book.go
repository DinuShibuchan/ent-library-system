package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Book holds the schema definition for the Book entity.
type Book struct {
	ent.Schema
}

// Fields of the Book.
func (Book) Fields() []ent.Field {
	return []ent.Field{
		field.String("title").
			NotEmpty(),
		field.String("isbn").
			NotEmpty().
			Unique(),
		field.Int("published_year").
			Positive().
			Min(1000).
			Max(2100),
	}
}

// Edges of the Book.
func (Book) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("author", Author.Type).
			Ref("books").
			Unique().
			Required(),
		edge.To("loans", Loan.Type),
		edge.To("categories", Category.Type),
	}
}
