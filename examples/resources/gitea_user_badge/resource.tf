resource "gitea_user_badge" "contributor" {
  username    = "alice"
  badge_slugs = ["contributor", "early-adopter"]
}
