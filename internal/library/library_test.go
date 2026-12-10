package library_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"library/ent"
	"library/ent/book"
	"library/ent/enttest"
	"library/ent/loan"
	"library/internal/library"

	_ "github.com/mattn/go-sqlite3"
)

func newTestClient(t *testing.T) *ent.Client {
	t.Helper()
	client := enttest.Open(t, "sqlite3", "file:ent?mode=memory&_fk=1")
	t.Cleanup(func() {
		_ = client.Close()
	})
	return client
}

func TestSchemaValidation(t *testing.T) {
	ctx := context.Background()
	client := newTestClient(t)

	t.Run("rejects invalid author fields", func(t *testing.T) {
		if _, err := client.Author.Create().SetName("").SetEmail("a@b.com").Save(ctx); err == nil {
			t.Fatal("expected error for empty author name")
		}
		if _, err := client.Author.Create().SetName("Valid").SetEmail("not-an-email").Save(ctx); err == nil {
			t.Fatal("expected error for invalid email")
		}
	})

	t.Run("rejects invalid book fields and duplicate isbn", func(t *testing.T) {
		a, err := client.Author.Create().SetName("Author").SetEmail("author@example.com").Save(ctx)
		if err != nil {
			t.Fatalf("create author: %v", err)
		}
		if _, err := client.Book.Create().SetTitle("Bad Year").SetIsbn("111").SetPublishedYear(500).SetAuthor(a).Save(ctx); err == nil {
			t.Fatal("expected error for published_year < 1000")
		}
		if _, err := client.Book.Create().SetTitle("Good").SetIsbn("111").SetPublishedYear(2020).SetAuthor(a).Save(ctx); err != nil {
			t.Fatalf("create valid book: %v", err)
		}
		if _, err := client.Book.Create().SetTitle("Dup").SetIsbn("111").SetPublishedYear(2021).SetAuthor(a).Save(ctx); err == nil {
			t.Fatal("expected unique constraint error for duplicate ISBN")
		}
	})
}

func TestQueriesAndSeedCounts(t *testing.T) {
	ctx := context.Background()
	client := newTestClient(t)

	summary, err := library.SeedData(ctx, client)
	if err != nil {
		t.Fatalf("SeedData: %v", err)
	}

	if n, err := client.Author.Query().Count(ctx); err != nil || n != 3 {
		t.Fatalf("expected 3 authors, got %d (err=%v)", n, err)
	}
	if n, err := client.Book.Query().Count(ctx); err != nil || n != 6 {
		t.Fatalf("expected 6 books, got %d (err=%v)", n, err)
	}
	if n, err := client.Member.Query().Count(ctx); err != nil || n != 3 {
		t.Fatalf("expected 3 members, got %d (err=%v)", n, err)
	}
	if n, err := client.Loan.Query().Count(ctx); err != nil || n != 5 {
		t.Fatalf("expected 5 loans, got %d (err=%v)", n, err)
	}

	t.Run("BooksByAuthor", func(t *testing.T) {
		books, err := library.BooksByAuthor(ctx, client, summary.PrimaryAuthor.Email)
		if err != nil {
			t.Fatalf("BooksByAuthor: %v", err)
		}
		if len(books) != 3 {
			t.Fatalf("expected 3 books, got %d", len(books))
		}
		if _, err := library.BooksByAuthor(ctx, client, ""); !errors.Is(err, library.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for empty email, got %v", err)
		}
	})

	t.Run("ActiveLoans", func(t *testing.T) {
		loans, err := library.ActiveLoans(ctx, client)
		if err != nil {
			t.Fatalf("ActiveLoans: %v", err)
		}
		if len(loans) != 4 {
			t.Fatalf("expected 4 active loans, got %d", len(loans))
		}
	})

	t.Run("MembersWithOverdueLoans", func(t *testing.T) {
		overdue, err := library.MembersWithOverdueLoans(ctx, client, time.Now())
		if err != nil {
			t.Fatalf("MembersWithOverdueLoans: %v", err)
		}
		if len(overdue) != 2 {
			t.Fatalf("expected 2 overdue members, got %d", len(overdue))
		}
	})

	t.Run("BookCountsByAuthor", func(t *testing.T) {
		counts, err := library.BookCountsByAuthor(ctx, client)
		if err != nil {
			t.Fatalf("BookCountsByAuthor: %v", err)
		}
		if len(counts) != 3 {
			t.Fatalf("expected 3 authors, got %d", len(counts))
		}
		total := 0
		for _, c := range counts {
			total += c.BookCount
		}
		if total != 6 {
			t.Fatalf("expected total 6 books across authors, got %d", total)
		}
	})

	t.Run("BookCategoriesM2N", func(t *testing.T) {
		cats, err := client.Book.Query().Where(book.IsbnEQ("978-1449373320")).QueryCategories().Count(ctx)
		if err != nil || cats != 2 {
			t.Fatalf("expected 2 categories on DDIA, got %d (err=%v)", cats, err)
		}
	})
}

func TestReturnDeleteAndBorrowTransaction(t *testing.T) {
	ctx := context.Background()
	client := newTestClient(t)

	summary, err := library.SeedData(ctx, client)
	if err != nil {
		t.Fatalf("SeedData: %v", err)
	}

	now := time.Now()

	t.Run("ReturnLoan and double-return guard", func(t *testing.T) {
		returned, err := library.ReturnLoan(ctx, client, summary.LoanToReturn.ID, now)
		if err != nil {
			t.Fatalf("ReturnLoan: %v", err)
		}
		if returned.ReturnedAt == nil {
			t.Fatal("expected ReturnedAt to be set")
		}
		if _, err := library.ReturnLoan(ctx, client, summary.LoanToReturn.ID, now); !errors.Is(err, library.ErrLoanAlreadyReturned) {
			t.Fatalf("expected ErrLoanAlreadyReturned, got %v", err)
		}
	})

	t.Run("DeleteMembersWithoutLoans", func(t *testing.T) {
		deleted, err := library.DeleteMembersWithoutLoans(ctx, client)
		if err != nil {
			t.Fatalf("DeleteMembersWithoutLoans: %v", err)
		}
		if len(deleted) != 1 || deleted[0].Name != "Karthik Menon" {
			t.Fatalf("expected Karthik Menon to be deleted, got %+v", deleted)
		}
		remaining, err := client.Member.Query().Count(ctx)
		if err != nil || remaining != 2 {
			t.Fatalf("expected 2 remaining members, got %d (err=%v)", remaining, err)
		}
	})

	t.Run("BorrowBook transaction rollback and commit", func(t *testing.T) {
		dueAt := now.AddDate(0, 0, 14)
		beforeCount, err := client.Loan.Query().Count(ctx)
		if err != nil {
			t.Fatalf("count loans: %v", err)
		}

		// Fails when book is already on loan and rolls back.
		if _, err := library.BorrowBook(ctx, client, summary.Priya.ID, summary.AlreadyLoanedBook.ID, dueAt); !errors.Is(err, library.ErrBookAlreadyOnLoan) {
			t.Fatalf("expected ErrBookAlreadyOnLoan, got %v", err)
		}
		afterFailCount, err := client.Loan.Query().Count(ctx)
		if err != nil || afterFailCount != beforeCount {
			t.Fatalf("expected loan count unchanged (%d -> %d) after rollback", beforeCount, afterFailCount)
		}

		// Fails on invalid inputs.
		if _, err := library.BorrowBook(ctx, client, 0, summary.AvailableBook.ID, dueAt); !errors.Is(err, library.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for memberID=0, got %v", err)
		}
		if _, err := library.BorrowBook(ctx, client, summary.Priya.ID, summary.AvailableBook.ID, now.Add(-time.Hour)); !errors.Is(err, library.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for past dueAt, got %v", err)
		}

		// Succeeds when book is available.
		created, err := library.BorrowBook(ctx, client, summary.Priya.ID, summary.AvailableBook.ID, dueAt)
		if err != nil {
			t.Fatalf("BorrowBook available book: %v", err)
		}
		if created.ReturnedAt != nil {
			t.Fatal("expected new loan ReturnedAt to be nil")
		}

		// Verify loan was persisted.
		activeForBook, err := client.Loan.Query().
			Where(loan.HasBookWith(book.ID(summary.AvailableBook.ID)), loan.ReturnedAtIsNil()).
			Count(ctx)
		if err != nil || activeForBook != 1 {
			t.Fatalf("expected 1 active loan for borrowed book, got %d (err=%v)", activeForBook, err)
		}
	})
}
