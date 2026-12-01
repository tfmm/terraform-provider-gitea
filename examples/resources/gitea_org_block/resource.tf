resource "gitea_org_block" "spammer" {
  org      = "my-org"
  username = "spammer"
  note     = "Spam"
}
