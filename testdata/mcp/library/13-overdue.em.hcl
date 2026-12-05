automation "send_overdue_notice" {
  title = "Send Overdue Notice"
  owner = bounded_context.lending

  readmodel "overdue_loans" {
    title    = "Overdue loans"
    question = "Which loans are past due?"
    fields   = [field_type.lending.member_id, field_type.lending.due_date]
    from     = [event.lending.book_borrowed]
    to       = [processor.overdue_reminder]
  }

  processor "overdue_reminder" {
    title = "Overdue reminder"
    to    = [command.send_notice]
  }

  command "send_notice" {
    title  = "Send notice"
    fields = [field_type.lending.member_id]
    to     = [event.lending.overdue_notice_sent]
  }
}
