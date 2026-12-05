state_change "borrow_book" {
  title       = "Borrow Book"
  description = "A member borrows a book at the desk."
  owner       = bounded_context.lending

  screen "loan_desk" {
    title = "Loan desk"
    actor = actor.librarian
    to    = [command.borrow_book]

    field "book" {
      type = field_type.catalog.book_id
    }

    field "member" {
      type = field_type.lending.member_id
    }
  }

  command "borrow_book" {
    title       = "Borrow book"
    description = "Lends one book to one member."
    fields      = [field_type.catalog.book_id, field_type.lending.member_id, field_type.lending.due_date]
    to          = [event.lending.book_borrowed]
  }

  field_source {
    inputs = [screen.loan_desk.field.book]
    target = command.borrow_book.field.book_id
  }

  field_source {
    inputs = [command.borrow_book.field.book_id]
    target = event.lending.book_borrowed.field.book_id
  }

  scenario "book_is_lent" {
    title = "A book on the shelf is lent"
    case  = "happy_path"

    given {
      examples = [{ book_id = "5f0c6b1e-2a33-4c6e-9d2f-1d7a9b0e4c11", book_title = "Dune" }]
      event    = event.catalog.book_added
    }

    when {
      examples = [{ book_id = "5f0c6b1e-2a33-4c6e-9d2f-1d7a9b0e4c11", member_id = "0b1d2c3e-4f50-4a61-8b72-9c83d4e5f601", due_date = "2026-12-24" }]
      command  = command.borrow_book
    }

    then {
      event = event.lending.book_borrowed
    }
  }

  scenario "lent_book_is_refused" {
    title = "A lent book cannot be lent again"
    case  = "state_violation"

    given {
      event = event.lending.book_borrowed
    }

    when {
      command = command.borrow_book
    }

    then {
      error = "The book is already on loan."
    }
  }
}
