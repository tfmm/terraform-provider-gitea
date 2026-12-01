resource "gitea_user_webhook" "notify" {
  type         = "slack"
  url          = "https://hooks.slack.com/services/XXX"
  events       = ["push"]
  channel      = "#dev"
}
