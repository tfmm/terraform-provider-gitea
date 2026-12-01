resource "gitea_project" "roadmap" {
  scope            = "repo"
  repository_owner = "my-org"
  repository       = "my-repo"
  title            = "Roadmap"
  description      = "Planned work"
  template_type    = "basic_kanban"
  card_type        = "text_only"
}

# Org-level and user-level projects:
#   scope = "org",  org = "my-org"
#   scope = "user"
