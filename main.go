package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"library/ent"
	"library/ent/author"
	"library/ent/book"
	"library/ent/loan"
	"library/ent/member"

	_ "github.com/mattn/go-sqlite3"
)

const dbFile = "library.db"

func main() {
	// Start with a fresh SQLite database for reproducible demo runs.
	if err := os.Remove(dbFile); err != nil && !os.IsNotExist(err) {
		log.Fatalf("failed removing existing db: %v", err)
	}

	client, err := ent.Open("sqlite3", fmt.Sprintf("file:%s?_fk=1", dbFile))
	if err != nil {
		log.Fatalf("failed opening connection to sqlite: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	// Auto-migrate schema.
	if err := client.Schema.Create(ctx); err != nil {
		log.Fatalf("failed creating schema resources: %v", err)
	}
	fmt.Println("Database connected and schema migrated successfully.")

	// Seed 3 authors, 6 books, 3 members, 5 loans (plus categories).
	seedResult, err := seedData(ctx, client)
	if err != nil {
		log.Fatalf("failed seeding data: %v", err)
	}
	fmt.Println("Seeded 3 authors, 6 books, 3 members, 5 loans, and 3 categories.")

	// 1. All books by one author.
	fmt.Println("\n--- 1. All books by Robert C. Martin ---")
	booksByAuthor, err := client.Book.Query().
		Where(book.HasAuthorWith(author.EmailEQ("robert@cleancode.dev"))).
		WithCategories().
		Order(ent.Asc(book.FieldPublishedYear)).
		All(ctx)
	if err != nil {
		log.Fatalf("query 1 failed: %v", err)
	}
	for _, b := range booksByAuthor {
		fmt.Printf("- %s (%d) [ISBN: %s]\n", b.Title, b.PublishedYear, b.Isbn)
	}

	// 2. Books on loan now (not returned).
	fmt.Println("\n--- 2. Books currently on loan (not returned) ---")
	activeLoans, err := client.Loan.Query().
		Where(loan.ReturnedAtIsNil()).
		WithBook().
		WithMember().
		Order(ent.Asc(loan.FieldDueAt)).
		All(ctx)
	if err != nil {
		log.Fatalf("query 2 failed: %v", err)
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
	overdueMembers, err := client.Member.Query().
		Where(member.HasLoansWith(
			loan.ReturnedAtIsNil(),
			loan.DueAtLT(now),
		)).
		WithLoans(func(q *ent.LoanQuery) {
			q.Where(loan.ReturnedAtIsNil(), loan.DueAtLT(now)).WithBook()
		}).
		All(ctx)
	if err != nil {
		log.Fatalf("query 3 failed: %v", err)
	}
	for _, m := range overdueMembers {
		fmt.Printf("- %s (%s):\n", m.Name, m.Email)
		for _, l := range m.Edges.Loans {
			fmt.Printf("  * %q was due on %s\n", l.Edges.Book.Title, l.DueAt.Format("2006-01-02"))
		}
	}

	// 4. Number of books per author.
	fmt.Println("\n--- 4. Number of books per author ---")
	authors, err := client.Author.Query().
		WithBooks().
		Order(ent.Asc(author.FieldName)).
		All(ctx)
	if err != nil {
		log.Fatalf("query 4 failed: %v", err)
	}
	for _, a := range authors {
		fmt.Printf("- %s: %d book(s)\n", a.Name, len(a.Edges.Books))
	}

	// 5. Return a loan, then delete a member with no loans.
	fmt.Println("\n--- 5. Return a loan, then delete a member with no loans ---")
	returnedLoan, err := seedResult.loanToReturn.Update().
		SetReturnedAt(now).
		Save(ctx)
	if err != nil {
		log.Fatalf("failed returning loan: %v", err)
	}
	fmt.Printf("Returned loan #%d at %s\n", returnedLoan.ID, returnedLoan.ReturnedAt.Format("2006-01-02 15:04:05"))

	membersWithoutLoans, err := client.Member.Query().
		Where(member.Not(member.HasLoans())).
		All(ctx)
	if err != nil {
		log.Fatalf("failed querying members without loans: %v", err)
	}
	for _, m := range membersWithoutLoans {
		if err := client.Member.DeleteOne(m).Exec(ctx); err != nil {
			log.Fatalf("failed deleting member %s: %v", m.Name, err)
		}
		fmt.Printf("Deleted member with no loans: %s (%s)\n", m.Name, m.Email)
	}

	// Bonus: Borrow a book inside a transaction that fails if the book is already on loan.
	fmt.Println("\n--- Bonus: Borrow book in transaction ---")
	dueAt := now.AddDate(0, 0, 14)

	// Case A: Book is already on loan -> transaction fails and rolls back.
	_, err = BorrowBook(ctx, client, seedResult.priya.ID, seedResult.alreadyLoanedBook.ID, dueAt)
	if err != nil {
		fmt.Printf("Expected failure borrowing %q: %v\n", seedResult.alreadyLoanedBook.Title, err)
	} else {
		log.Fatalf("expected error when borrowing already loaned book, got nil")
	}

	// Case B: Book is available -> transaction succeeds.
	newLoan, err := BorrowBook(ctx, client, seedResult.priya.ID, seedResult.availableBook.ID, dueAt)
	if err != nil {
		log.Fatalf("unexpected error borrowing available book: %v", err)
	}
	fmt.Printf("Successfully borrowed %q (loan #%d, due %s)\n",
		seedResult.availableBook.Title,
		newLoan.ID,
		newLoan.DueAt.Format("2006-01-02"),
	)
}

type seedSummary struct {
	priya             *ent.Member
	alreadyLoanedBook *ent.Book
	availableBook     *ent.Book
	loanToReturn      *ent.Loan
}

func seedData(ctx context.Context, client *ent.Client) (*seedSummary, error) {
	now := time.Now()

	// Categories (Bonus M:N)
	catSE, err := client.Category.Create().SetName("Software Engineering").Save(ctx)
	if err != nil {
		return nil, err
	}
	catDS, err := client.Category.Create().SetName("Distributed Systems").Save(ctx)
	if err != nil {
		return nil, err
	}
	catGo, err := client.Category.Create().SetName("Go Programming").Save(ctx)
	if err != nil {
		return nil, err
	}

	// 3 Authors
	robert, err := client.Author.Create().
		SetName("Robert C. Martin").
		SetEmail("robert@cleancode.dev").
		Save(ctx)
	if err != nil {
		return nil, err
	}
	kleppmann, err := client.Author.Create().
		SetName("Martin Kleppmann").
		SetEmail("martin@dataintensive.dev").
		Save(ctx)
	if err != nil {
		return nil, err
	}
	donovan, err := client.Author.Create().
		SetName("Alan Donovan").
		SetEmail("alan@gopl.io").
		Save(ctx)
	if err != nil {
		return nil, err
	}

	// 6 Books
	b1, err := client.Book.Create().
		SetTitle("Clean Code").
		SetIsbn("978-0132350884").
		SetPublishedYear(2008).
		SetAuthor(robert).
		AddCategories(catSE).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	b2, err := client.Book.Create().
		SetTitle("Clean Architecture").
		SetIsbn("978-0134494166").
		SetPublishedYear(2017).
		SetAuthor(robert).
		AddCategories(catSE).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	b3, err := client.Book.Create().
		SetTitle("The Clean Coder").
		SetIsbn("978-0137081073").
		SetPublishedYear(2011).
		SetAuthor(robert).
		AddCategories(catSE).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	b4, err := client.Book.Create().
		SetTitle("Designing Data-Intensive Applications").
		SetIsbn("978-1449373320").
		SetPublishedYear(2017).
		SetAuthor(kleppmann).
		AddCategories(catDS, catSE).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	b5, err := client.Book.Create().
		SetTitle("Distributed Systems for Fun and Profit").
		SetIsbn("978-1491903094").
		SetPublishedYear(2013).
		SetAuthor(kleppmann).
		AddCategories(catDS).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	b6, err := client.Book.Create().
		SetTitle("The Go Programming Language").
		SetIsbn("978-0134190440").
		SetPublishedYear(2015).
		SetAuthor(donovan).
		AddCategories(catGo, catSE).
		Save(ctx)
	if err != nil {
		return nil, err
	}

	// 3 Members
	aarav, err := client.Member.Create().
		SetName("Aarav Sharma").
		SetEmail("aarav@example.com").
		SetJoinedAt(now.AddDate(0, 0, -60)).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	priya, err := client.Member.Create().
		SetName("Priya Nair").
		SetEmail("priya@example.com").
		SetJoinedAt(now.AddDate(0, 0, -45)).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	_, err = client.Member.Create().
		SetName("Karthik Menon").
		SetEmail("karthik@example.com").
		SetJoinedAt(now.AddDate(0, 0, -10)).
		Save(ctx)
	if err != nil {
		return nil, err
	}

	// 5 Loans
	// 1) Overdue loan for Aarav
	_, err = client.Loan.Create().
		SetMember(aarav).
		SetBook(b1).
		SetBorrowedAt(now.AddDate(0, 0, -20)).
		SetDueAt(now.AddDate(0, 0, -6)).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	// 2) Active (not overdue) loan for Aarav
	_, err = client.Loan.Create().
		SetMember(aarav).
		SetBook(b4).
		SetBorrowedAt(now.AddDate(0, 0, -5)).
		SetDueAt(now.AddDate(0, 0, 9)).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	// 3) Overdue loan for Priya
	_, err = client.Loan.Create().
		SetMember(priya).
		SetBook(b6).
		SetBorrowedAt(now.AddDate(0, 0, -18)).
		SetDueAt(now.AddDate(0, 0, -4)).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	// 4) Active loan for Priya (to be returned in Query 5)
	loanToReturn, err := client.Loan.Create().
		SetMember(priya).
		SetBook(b2).
		SetBorrowedAt(now.AddDate(0, 0, -3)).
		SetDueAt(now.AddDate(0, 0, 11)).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	// 5) Returned loan for Aarav
	_, err = client.Loan.Create().
		SetMember(aarav).
		SetBook(b3).
		SetBorrowedAt(now.AddDate(0, 0, -30)).
		SetDueAt(now.AddDate(0, 0, -16)).
		SetReturnedAt(now.AddDate(0, 0, -18)).
		Save(ctx)
	if err != nil {
		return nil, err
	}

	return &seedSummary{
		priya:             priya,
		alreadyLoanedBook: b1,
		availableBook:     b5,
		loanToReturn:      loanToReturn,
	}, nil
}

// BorrowBook creates a loan inside a transaction, failing if the book already has an active (unreturned) loan.
func BorrowBook(ctx context.Context, client *ent.Client, memberID, bookID int, dueAt time.Time) (*ent.Loan, error) {
	tx, err := client.Tx(ctx)
	if err != nil {
		return nil, fmt.Errorf("starting transaction: %w", err)
	}
	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback()
			panic(r)
		}
	}()

	onLoan, err := tx.Loan.Query().
		Where(
			loan.HasBookWith(book.ID(bookID)),
			loan.ReturnedAtIsNil(),
		).
		Exist(ctx)
	if err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("checking active loan: %w", err)
	}
	if onLoan {
		_ = tx.Rollback()
		return nil, fmt.Errorf("book %d is already on loan", bookID)
	}

	created, err := tx.Loan.Create().
		SetMemberID(memberID).
		SetBookID(bookID).
		SetBorrowedAt(time.Now()).
		SetDueAt(dueAt).
		Save(ctx)
	if err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("creating loan: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}
	return created, nil
}
