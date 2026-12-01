resource "gitea_project_issue" "card" {
  scope            = "repo"
  repository_owner = "my-org"
  repository       = "my-repo"
  project_id       = gitea_project.roadmap.id
  column_id        = gitea_project_column.review.id
  issue_id         = 123 # the issue's global ID, not its repository index
}
