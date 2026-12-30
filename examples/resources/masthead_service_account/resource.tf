resource "google_service_account" "reporting" {
  project    = "example-project"
  account_id = "masthead-reporting"
}

# Reads Masthead data over MCP, for example from a scheduled job.
resource "masthead_service_account" "reporting" {
  email       = google_service_account.reporting.email
  description = "Weekly incident report"
}

# Can also make changes, such as updating table priorities.
resource "masthead_service_account" "priorities" {
  email       = "table-priorities@example-project.iam.gserviceaccount.com"
  description = "Sets table priorities"
  read_only   = false
}
