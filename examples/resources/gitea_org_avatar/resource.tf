resource "gitea_org_avatar" "example" {
  org          = "my-org"
  image_base64 = filebase64("${path.module}/avatar.png")
}
