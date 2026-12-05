# Synthetic library model for the emhcl mcp tests: two bounded contexts, two
# chapters, one automation, and a rejection scenario, split over files.

board {
  workflows = [
    workflow.add_book,
    workflow.borrow_book,
    workflow.current_loans,
    workflow.send_overdue_notice,
  ]
}

actor "librarian" {
  title         = "Librarian"
  auth_required = true
}

bounded_context "catalog" {
  title       = "Catalog"
  description = "The books that the library owns."

  aggregate "book" {
    title = "Book"
  }

  field_type "book_id" {
    type         = "UUID"
    id_attribute = true
    example      = "5f0c6b1e-2a33-4c6e-9d2f-1d7a9b0e4c11"
  }

  field_type "book_title" {
    type    = "String"
    example = "Dune"
  }

  event "book_added" {
    title       = "Book Added"
    description = "Records that a book joined the shelves."
    aggregate   = aggregate.book
    fields      = [field_type.book_id, field_type.book_title]
  }
}

bounded_context "lending" {
  title       = "Lending"
  description = "Loans of books to members."

  aggregate "loan" {
    title = "Loan"
  }

  field_type "member_id" {
    type    = "UUID"
    example = "0b1d2c3e-4f50-4a61-8b72-9c83d4e5f601"
  }

  field_type "due_date" {
    type    = "Date"
    example = "2026-12-24"
  }

  event "book_borrowed" {
    title       = "Book Borrowed"
    description = "Records that a member took a book home."
    aggregate   = aggregate.loan

    field "book_id" {
      type = field_type.catalog.book_id
    }

    field "member_id" {
      type = field_type.member_id
    }

    field "due_date" {
      type = field_type.due_date
    }
  }

  event "overdue_notice_sent" {
    title     = "Overdue Notice Sent"
    aggregate = aggregate.loan
    fields    = [field_type.member_id]
  }
}
