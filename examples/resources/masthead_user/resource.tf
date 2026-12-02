resource "masthead_user" "analyst" {
  email = "analyst@example.com"
  role  = "USER"
}

resource "masthead_user" "admin" {
  email = "admin@example.com"
  role  = "OWNER"
}
