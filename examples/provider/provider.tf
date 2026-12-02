terraform {
  required_providers {
    masthead = {
      source = "masthead-data/masthead"
    }
  }
}

# The token can also come from the MASTHEAD_API_TOKEN environment variable; then the block can be empty.
provider "masthead" {
  api_token = var.api_token
}

variable "api_token" {
  type      = string
  sensitive = true
}
