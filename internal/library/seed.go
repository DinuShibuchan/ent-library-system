package library

import (
	"context"
	"fmt"
	"time"

	"library/ent"
)

// SeedSummary holds references to seeded records used by demo queries and tests.
type SeedSummary struct {
	PrimaryAuthor     *ent.Author
	Priya             *ent.Member
	AlreadyLoanedBook *ent.Book
	AvailableBook     *ent.Book
	LoanToReturn      *ent.Loan
}

// SeedData populates the database with 3 authors, 6 books, 3 members, 5 loans, and 3 categories.
func SeedData(ctx context.Context, client *ent.Client) (*SeedSummary, error) {
	now := time.Now()

	// Categories (Bonus M:N)
	catSE, err := client.Category.Create().SetName("Software Engineering").Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create category Software Engineering: %w", err)
	}
	catDS, err := client.Category.Create().SetName("Distributed Systems").Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create category Distributed Systems: %w", err)
	}
	catGo, err := client.Category.Create().SetName("Go Programming").Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create category Go Programming: %w", err)
	}

	// 3 Authors
	robert, err := client.Author.Create().
		SetName("Robert C. Martin").
		SetEmail("robert@cleancode.dev").
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create author Robert C. Martin: %w", err)
	}
	kleppmann, err := client.Author.Create().
		SetName("Martin Kleppmann").
		SetEmail("martin@dataintensive.dev").
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create author Martin Kleppmann: %w", err)
	}
	donovan, err := client.Author.Create().
		SetName("Alan Donovan").
		SetEmail("alan@gopl.io").
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create author Alan Donovan: %w", err)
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
		return nil, fmt.Errorf("create book Clean Code: %w", err)
	}
	b2, err := client.Book.Create().
		SetTitle("Clean Architecture").
		SetIsbn("978-0134494166").
		SetPublishedYear(2017).
		SetAuthor(robert).
		AddCategories(catSE).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create book Clean Architecture: %w", err)
	}
	b3, err := client.Book.Create().
		SetTitle("The Clean Coder").
		SetIsbn("978-0137081073").
		SetPublishedYear(2011).
		SetAuthor(robert).
		AddCategories(catSE).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create book The Clean Coder: %w", err)
	}
	b4, err := client.Book.Create().
		SetTitle("Designing Data-Intensive Applications").
		SetIsbn("978-1449373320").
		SetPublishedYear(2017).
		SetAuthor(kleppmann).
		AddCategories(catDS, catSE).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create book DDIA: %w", err)
	}
	b5, err := client.Book.Create().
		SetTitle("Distributed Systems for Fun and Profit").
		SetIsbn("978-1491903094").
		SetPublishedYear(2013).
		SetAuthor(kleppmann).
		AddCategories(catDS).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create book Distributed Systems: %w", err)
	}
	b6, err := client.Book.Create().
		SetTitle("The Go Programming Language").
		SetIsbn("978-0134190440").
		SetPublishedYear(2015).
		SetAuthor(donovan).
		AddCategories(catGo, catSE).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create book Go Programming Language: %w", err)
	}

	// 3 Members
	aarav, err := client.Member.Create().
		SetName("Aarav Sharma").
		SetEmail("aarav@example.com").
		SetJoinedAt(now.AddDate(0, 0, -60)).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create member Aarav: %w", err)
	}
	priya, err := client.Member.Create().
		SetName("Priya Nair").
		SetEmail("priya@example.com").
		SetJoinedAt(now.AddDate(0, 0, -45)).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create member Priya: %w", err)
	}
	if _, err := client.Member.Create().
		SetName("Karthik Menon").
		SetEmail("karthik@example.com").
		SetJoinedAt(now.AddDate(0, 0, -10)).
		Save(ctx); err != nil {
		return nil, fmt.Errorf("create member Karthik: %w", err)
	}

	// 5 Loans
	if _, err := client.Loan.Create().
		SetMember(aarav).
		SetBook(b1).
		SetBorrowedAt(now.AddDate(0, 0, -20)).
		SetDueAt(now.AddDate(0, 0, -6)).
		Save(ctx); err != nil {
		return nil, fmt.Errorf("create loan 1: %w", err)
	}
	if _, err := client.Loan.Create().
		SetMember(aarav).
		SetBook(b4).
		SetBorrowedAt(now.AddDate(0, 0, -5)).
		SetDueAt(now.AddDate(0, 0, 9)).
		Save(ctx); err != nil {
		return nil, fmt.Errorf("create loan 2: %w", err)
	}
	if _, err := client.Loan.Create().
		SetMember(priya).
		SetBook(b6).
		SetBorrowedAt(now.AddDate(0, 0, -18)).
		SetDueAt(now.AddDate(0, 0, -4)).
		Save(ctx); err != nil {
		return nil, fmt.Errorf("create loan 3: %w", err)
	}
	loanToReturn, err := client.Loan.Create().
		SetMember(priya).
		SetBook(b2).
		SetBorrowedAt(now.AddDate(0, 0, -3)).
		SetDueAt(now.AddDate(0, 0, 11)).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create loan 4: %w", err)
	}
	if _, err := client.Loan.Create().
		SetMember(aarav).
		SetBook(b3).
		SetBorrowedAt(now.AddDate(0, 0, -30)).
		SetDueAt(now.AddDate(0, 0, -16)).
		SetReturnedAt(now.AddDate(0, 0, -18)).
		Save(ctx); err != nil {
		return nil, fmt.Errorf("create loan 5: %w", err)
	}

	return &SeedSummary{
		PrimaryAuthor:     robert,
		Priya:             priya,
		AlreadyLoanedBook: b1,
		AvailableBook:     b5,
		LoanToReturn:      loanToReturn,
	}, nil
}
