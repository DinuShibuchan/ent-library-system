package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"library/ent"
	"library/internal/library"

	_ "github.com/mattn/go-sqlite3"
)

const dbFile = "library.db"

func main() {
	debug := flag.Bool("debug", false, "enable SQL query debug logging")
	flag.Parse()

	if err := run(context.Background(), *debug); err != nil {
		log.Fatalf("application error: %v", err)
	}
}

func run(ctx context.Context, debug bool) error {
	// Start with a fresh SQLite database for reproducible demo runs.
	if err := os.Remove(dbFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove existing db: %w", err)
	}

	client, err := ent.Open("sqlite3", fmt.Sprintf("file:%s?_fk=1", dbFile))
	if err != nil {
		return fmt.Errorf("open sqlite connection: %w", err)
	}
	defer client.Close()

	if debug {
		client = client.Debug()
	}

	if err := client.Schema.Create(ctx); err != nil {
		return fmt.Errorf("auto-migrate schema: %w", err)
	}
	fmt.Println("Database connected and schema migrated successfully.")

	seedResult, err := library.SeedData(ctx, client)
	if err != nil {
		return fmt.Errorf("seed data: %w", err)
	}
	fmt.Println("Seeded 3 authors, 6 books, 3 members, 5 loans, and 3 categories.")

	// 1. All books by one author.
	fmt.Println("\n--- 1. All books by Robert C. Martin ---")
	booksByAuthor, err := library.BooksByAuthor(ctx, client, seedResult.PrimaryAuthor.Email)
	if err != nil {
		return fmt.Errorf("query books by author: %w", err)
	}
	for _, b := range booksByAuthor {
		fmt.Printf("- %s (%d) [ISBN: %s]\n", b.Title, b.PublishedYear, b.Isbn)
	}

	// 2. Books on loan now (not returned).
	fmt.Println("\n--- 2. Books currently on loan (not returned) ---")
	activeLoans, err := library.ActiveLoans(ctx, client)
	if err != nil {
		return fmt.Errorf("query active loans: %w", err)
	}
	for _, l := range activeLoans {
		fmt.Printf("- %q borrowed by %s (due %s)\n",
			l.Edges.Book.Title,
			l.Edges.Member.Name,
			l.DueAt.Format("2006-01-02"),
		)
	}

	// 3. Members with overdue loans.
	now := time.Now()
	fmt.Println("\n--- 3. Members with overdue loans ---")
	overdueMembers, err := library.MembersWithOverdueLoans(ctx, client, now)
	if err != nil {
		return fmt.Errorf("query overdue members: %w", err)
	}
	for _, m := range overdueMembers {
		fmt.Printf("- %s (%s):\n", m.Name, m.Email)
		for _, l := range m.Edges.Loans {
			fmt.Printf("  * %q was due on %s\n", l.Edges.Book.Title, l.DueAt.Format("2006-01-02"))
		}
	}

	// 4. Number of books per author.
	fmt.Println("\n--- 4. Number of books per author ---")
	authorCounts, err := library.BookCountsByAuthor(ctx, client)
	if err != nil {
		return fmt.Errorf("query book counts per author: %w", err)
	}
	for _, ac := range authorCounts {
		fmt.Printf("- %s: %d book(s)\n", ac.AuthorName, ac.BookCount)
	}

	// 5. Return a loan, then delete a member with no loans.
	fmt.Println("\n--- 5. Return a loan, then delete a member with no loans ---")
	returnedLoan, err := library.ReturnLoan(ctx, client, seedResult.LoanToReturn.ID, now)
	if err != nil {
		return fmt.Errorf("return loan: %w", err)
	}
	fmt.Printf("Returned loan #%d at %s\n", returnedLoan.ID, returnedLoan.ReturnedAt.Format("2006-01-02 15:04:05"))

	deletedMembers, err := library.DeleteMembersWithoutLoans(ctx, client)
	if err != nil {
		return fmt.Errorf("delete members without loans: %w", err)
	}
	for _, m := range deletedMembers {
		fmt.Printf("Deleted member with no loans: %s (%s)\n", m.Name, m.Email)
	}

	// Bonus: Borrow a book inside a transaction that fails if the book is already on loan.
	fmt.Println("\n--- Bonus: Borrow book in transaction ---")
	dueAt := now.AddDate(0, 0, 14)

	_, err = library.BorrowBook(ctx, client, seedResult.Priya.ID, seedResult.AlreadyLoanedBook.ID, dueAt)
	if !errors.Is(err, library.ErrBookAlreadyOnLoan) {
		return fmt.Errorf("expected ErrBookAlreadyOnLoan, got: %w", err)
	}
	fmt.Printf("Expected failure borrowing %q: %v\n", seedResult.AlreadyLoanedBook.Title, err)

	newLoan, err := library.BorrowBook(ctx, client, seedResult.Priya.ID, seedResult.AvailableBook.ID, dueAt)
	if err != nil {
		return fmt.Errorf("borrow available book: %w", err)
	}
	fmt.Printf("Successfully borrowed %q (loan #%d, due %s)\n",
		seedResult.AvailableBook.Title,
		newLoan.ID,
		newLoan.DueAt.Format("2006-01-02"),
	)

	return nil
}
