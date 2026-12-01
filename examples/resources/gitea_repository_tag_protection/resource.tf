resource "gitea_repository_tag_protection" "releases" {
  repository_owner    = "my-org"
  repository          = "my-repo"
  name_pattern        = "v*"
  whitelist_usernames = ["release-bot"]
  whitelist_teams     = ["release-managers"]
}
