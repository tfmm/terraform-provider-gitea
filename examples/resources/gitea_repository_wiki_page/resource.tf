resource "gitea_repository_wiki_page" "home" {
  repository_owner = "my-org"
  repository       = "my-repo"
  title            = "Home"
  content          = "# Welcome\n\nManaged by Terraform."
  message          = "Update home page"
}
