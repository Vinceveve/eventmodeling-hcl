state_change "add_book" {
  title = "Add Book"
  owner = bounded_context.catalog

  command "add_book" {
    title  = "Add book"
    fields = [field_type.catalog.book_id, field_type.catalog.book_title]
    to     = [event.catalog.book_added]
  }

  scenario "book_is_added" {
    case = "happy_path"

    when {
      command = command.add_book
    }

    then {
      event = event.catalog.book_added
    }
  }
}
