resource "gitea_repository_avatar" "example" {
  repository_owner = "my-org"
  repository       = "my-repo"
  image_base64     = filebase64("${path.module}/avatar.png")
}
