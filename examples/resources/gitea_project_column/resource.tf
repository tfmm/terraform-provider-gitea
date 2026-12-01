resource "gitea_project_column" "review" {
  scope            = "repo"
  repository_owner = "my-org"
  repository       = "my-repo"
  project_id       = gitea_project.roadmap.id
  title            = "In review"
  color            = "#ffcc00"
}
