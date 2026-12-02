resource "masthead_data_product" "revenue" {
  name             = "Revenue reporting"
  description      = "Tables behind the monthly revenue dashboards"
  data_domain_uuid = masthead_data_domain.finance.uuid

  data_assets = [
    {
      # a whole dataset
      type    = "DATASET"
      project = "my-project"
      dataset = "finance_marts"
    },
    {
      # a single table
      type    = "TABLE"
      project = "my-project"
      dataset = "finance_staging"
      table   = "invoices"
    },
  ]
}
