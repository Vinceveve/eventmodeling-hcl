state_view "current_loans" {
  title = "Current Loans"
  owner = bounded_context.lending

  readmodel "current_loans" {
    title    = "Current loans"
    question = "Which books are out?"
    fields   = [field_type.catalog.book_id, field_type.lending.member_id, field_type.lending.due_date]
    from     = [event.lending.book_borrowed]
    to       = [screen.loans_board]
  }

  screen "loans_board" {
    title = "Loans board"
    actor = actor.librarian
  }

  scenario "no_loan_yet" {
    empty_history = true

    then {
      expect_empty_list = true
      readmodel         = readmodel.current_loans
    }
  }
}
