# System webhook firing for every repository (admin token required).
resource "gitea_admin_webhook" "audit" {
  type         = "gitea"
  url          = "https://hooks.example.com/gitea"
  content_type = "json"
  events       = ["push", "pull_request"]
  active       = true
}
