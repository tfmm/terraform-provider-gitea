resource "gitea_repository_subscription" "watch" {
  repository_owner = "my-org"
  repository       = "my-repo"
}
