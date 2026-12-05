chapter "shelving" {
  title     = "Shelving"
  workflows = [workflow.add_book]
}

chapter "lending" {
  title       = "Lending"
  description = "From the desk to the reminder."
  workflows   = [workflow.send_overdue_notice, workflow.borrow_book, workflow.current_loans]
}
