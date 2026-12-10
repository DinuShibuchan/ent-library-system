package library

import (
	"context"
	"errors"
	"fmt"
	"time"

	"library/ent"
	"library/ent/author"
	"library/ent/book"
	"library/ent/loan"
	"library/ent/member"
)

var (
	// ErrBookAlreadyOnLoan is returned when borrowing a book that already has an unreturned loan.
	ErrBookAlreadyOnLoan = errors.New("book is already on loan")
	// ErrLoanAlreadyReturned is returned when returning a loan that was already returned.
	ErrLoanAlreadyReturned = errors.New("loan is already returned")
	// ErrInvalidInput is returned when required arguments are invalid.
	ErrInvalidInput = errors.New("invalid input")
)

// AuthorBookCount holds an author's name and total number of authored books.
type AuthorBookCount struct {
	AuthorName string
	BookCount  int
}

// BooksByAuthor returns all books written by the author with the given email, ordered by published year.
func BooksByAuthor(ctx context.Context, client *ent.Client, authorEmail string) ([]*ent.Book, error) {
	if authorEmail == "" {
		return nil, fmt.Errorf("%w: author email is required", ErrInvalidInput)
	}
	return client.Book.Query().
		Where(book.HasAuthorWith(author.EmailEQ(authorEmail))).
		WithCategories().
		Order(ent.Asc(book.FieldPublishedYear)).
		All(ctx)
}

// ActiveLoans returns all unreturned loans with their Book and Member edges eager-loaded.
func ActiveLoans(ctx context.Context, client *ent.Client) ([]*ent.Loan, error) {
	return client.Loan.Query().
		Where(loan.ReturnedAtIsNil()).
		WithBook().
		WithMember().
		Order(ent.Asc(loan.FieldDueAt)).
		All(ctx)
}

// MembersWithOverdueLoans returns members who have at least one unreturned loan past dueAt.
func MembersWithOverdueLoans(ctx context.Context, client *ent.Client, asOf time.Time) ([]*ent.Member, error) {
	return client.Member.Query().
		Where(member.HasLoansWith(
			loan.ReturnedAtIsNil(),
			loan.DueAtLT(asOf),
		)).
		WithLoans(func(q *ent.LoanQuery) {
			q.Where(loan.ReturnedAtIsNil(), loan.DueAtLT(asOf)).WithBook()
		}).
		Order(ent.Asc(member.FieldName)).
		All(ctx)
}

// BookCountsByAuthor returns the number of books for each author, ordered by author name.
func BookCountsByAuthor(ctx context.Context, client *ent.Client) ([]AuthorBookCount, error) {
	authors, err := client.Author.Query().
		WithBooks().
		Order(ent.Asc(author.FieldName)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	counts := make([]AuthorBookCount, 0, len(authors))
	for _, a := range authors {
		counts = append(counts, AuthorBookCount{
			AuthorName: a.Name,
			BookCount:  len(a.Edges.Books),
		})
	}
	return counts, nil
}

// ReturnLoan marks an active loan as returned at returnedAt inside a transaction.
func ReturnLoan(ctx context.Context, client *ent.Client, loanID int, returnedAt time.Time) (*ent.Loan, error) {
	if loanID <= 0 {
		return nil, fmt.Errorf("%w: loanID must be positive", ErrInvalidInput)
	}

	var updated *ent.Loan
	err := withTx(ctx, client, func(tx *ent.Tx) error {
		l, err := tx.Loan.Get(ctx, loanID)
		if err != nil {
			return fmt.Errorf("fetch loan %d: %w", loanID, err)
		}
		if l.ReturnedAt != nil {
			return fmt.Errorf("%w: loan %d", ErrLoanAlreadyReturned, loanID)
		}
		updated, err = l.Update().SetReturnedAt(returnedAt).Save(ctx)
		if err != nil {
			return fmt.Errorf("mark loan %d returned: %w", loanID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteMembersWithoutLoans deletes all members that have zero loans and returns the deleted records.
func DeleteMembersWithoutLoans(ctx context.Context, client *ent.Client) ([]*ent.Member, error) {
	var deleted []*ent.Member
	err := withTx(ctx, client, func(tx *ent.Tx) error {
		members, err := tx.Member.Query().
			Where(member.Not(member.HasLoans())).
			Order(ent.Asc(member.FieldName)).
			All(ctx)
		if err != nil {
			return fmt.Errorf("query members without loans: %w", err)
		}
		for _, m := range members {
			if err := tx.Member.DeleteOne(m).Exec(ctx); err != nil {
				return fmt.Errorf("delete member %d: %w", m.ID, err)
			}
			deleted = append(deleted, m)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return deleted, nil
}

// BorrowBook creates a loan inside a transaction, failing if the book is missing or already on loan.
func BorrowBook(ctx context.Context, client *ent.Client, memberID, bookID int, dueAt time.Time) (*ent.Loan, error) {
	if memberID <= 0 || bookID <= 0 {
		return nil, fmt.Errorf("%w: memberID and bookID must be positive", ErrInvalidInput)
	}
	now := time.Now()
	if !dueAt.After(now) {
		return nil, fmt.Errorf("%w: dueAt must be in the future", ErrInvalidInput)
	}

	var created *ent.Loan
	err := withTx(ctx, client, func(tx *ent.Tx) error {
		// Verify referenced member and book exist before checking loan status.
		if _, err := tx.Member.Get(ctx, memberID); err != nil {
			return fmt.Errorf("verify member %d: %w", memberID, err)
		}
		if _, err := tx.Book.Get(ctx, bookID); err != nil {
			return fmt.Errorf("verify book %d: %w", bookID, err)
		}

		onLoan, err := tx.Loan.Query().
			Where(
				loan.HasBookWith(book.ID(bookID)),
				loan.ReturnedAtIsNil(),
			).
			Exist(ctx)
		if err != nil {
			return fmt.Errorf("check active loan for book %d: %w", bookID, err)
		}
		if onLoan {
			return fmt.Errorf("%w: book %d", ErrBookAlreadyOnLoan, bookID)
		}

		created, err = tx.Loan.Create().
			SetMemberID(memberID).
			SetBookID(bookID).
			SetBorrowedAt(now).
			SetDueAt(dueAt).
			Save(ctx)
		if err != nil {
			return fmt.Errorf("create loan: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// withTx executes fn inside a database transaction, rolling back on error or panic.
func withTx(ctx context.Context, client *ent.Client, fn func(tx *ent.Tx) error) error {
	tx, err := client.Tx(ctx)
	if err != nil {
		return fmt.Errorf("start transaction: %w", err)
	}
	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback()
			panic(r)
		}
	}()

	if err := fn(tx); err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			return fmt.Errorf("%w (rollback failed: %v)", err, rerr)
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
