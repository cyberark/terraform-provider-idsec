resource "idsec_pamsh_account" "example_account" {
  name        = "example_account"
  platform_id = "WinDesktopLocal"
  username    = var.username
  address     = var.address
  secret      = var.secret
  safe_name   = var.safe_name
}

# Platform-specific properties. Keys are case-sensitive PVWA property names and are
# sent exactly as written; they must exist on the platform assigned to the account.
resource "idsec_pamsh_account" "example_account_with_properties" {
  name        = "example_account_with_properties"
  platform_id = "WinServerLocal"
  username    = var.username
  address     = var.address
  secret      = var.secret
  safe_name   = var.safe_name

  platform_account_properties = {
    Location  = "IT"
    OwnerName = "MSSPAdmin"
  }
}

# Disable automatic (CPM) management. This only takes effect in a safe that has a managing CPM
# (managing_cpm on idsec_pamsh_safe); in any other safe the account stays automatic.
resource "idsec_pamsh_account" "example_account_manual_management" {
  name        = "example_account_manual_management"
  platform_id = "WinDesktopLocal"
  username    = var.username
  address     = var.address
  secret      = var.secret
  safe_name   = var.safe_name

  secret_management = {
    automatic_management_enabled = false
    manual_management_reason     = "Secret is managed by Terraform"
  }
}
