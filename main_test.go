package main

import (
	"context"
	"testing"
	"time"

	"library/ent/author"
	"library/ent/book"
	"library/ent/enttest"
	"library/ent/loan"
	"library/ent/member"

	_ "github.com/mattn/go-sqlite3"
)

func TestLibrarySystem(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", "file:ent?mode=memory&_fk=1")
	defer client.Close()

	// Validation checks
	if _, err := client.Author.Create().SetName("").SetEmail("a@b.com").Save(ctx); err == nil {
		t.Fatal("expected validation error for empty author name")
	}
	if _, err := client.Author.Create().SetName("Valid").SetEmail("not-an-email").Save(ctx); err == nil {
		t.Fatal("expected validation error for invalid author email")
	}

	summary, err := seedData(ctx, client)
	if err != nil {
		t.Fatalf("seedData failed: %v", err)
	}

	// Verify seed counts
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

	// Verify books by Robert C. Martin
	robertBooks, err := client.Book.Query().
		Where(book.HasAuthorWith(author.EmailEQ("robert@cleancode.dev"))).
		All(ctx)
	if err != nil || len(robertBooks) != 3 {
		t.Fatalf("expected 3 books for Robert C. Martin, got %d (err=%v)", len(robertBooks), err)
	}

	// Verify active loans (4 unreturned initially)
	activeCount, err := client.Loan.Query().Where(loan.ReturnedAtIsNil()).Count(ctx)
	if err != nil || activeCount != 4 {
		t.Fatalf("expected 4 active loans, got %d (err=%v)", activeCount, err)
	}

	// Verify overdue members (Aarav and Priya)
	now := time.Now()
	overdueCount, err := client.Member.Query().
		Where(member.HasLoansWith(loan.ReturnedAtIsNil(), loan.DueAtLT(now))).
		Count(ctx)
	if err != nil || overdueCount != 2 {
		t.Fatalf("expected 2 overdue members, got %d (err=%v)", overdueCount, err)
	}

	// Verify M:N categories on Designing Data-Intensive Applications
	ddiaCats, err := client.Book.Query().
		Where(book.IsbnEQ("978-1449373320")).
		QueryCategories().
		Count(ctx)
	if err != nil || ddiaCats != 2 {
		t.Fatalf("expected 2 categories on DDIA, got %d (err=%v)", ddiaCats, err)
	}

	// Return a loan and delete member with no loans
	if _, err := summary.loanToReturn.Update().SetReturnedAt(now).Save(ctx); err != nil {
		t.Fatalf("failed returning loan: %v", err)
	}
	deleted, err := client.Member.Delete().Where(member.Not(member.HasLoans())).Exec(ctx)
	if err != nil || deleted != 1 {
		t.Fatalf("expected 1 deleted member without loans, got %d (err=%v)", deleted, err)
	}

	// Bonus: BorrowBook transaction fails if already on loan, succeeds if available
	dueAt := now.AddDate(0, 0, 14)
	if _, err := BorrowBook(ctx, client, summary.priya.ID, summary.alreadyLoanedBook.ID, dueAt); err == nil {
		t.Fatal("expected BorrowBook to fail for already loaned book")
	}
	if _, err := BorrowBook(ctx, client, summary.priya.ID, summary.availableBook.ID, dueAt); err != nil {
		t.Fatalf("expected BorrowBook to succeed for available book, got: %v", err)
	}
}
