resource "gitea_user_avatar" "example" {
  image_base64 = filebase64("${path.module}/avatar.png")
}
