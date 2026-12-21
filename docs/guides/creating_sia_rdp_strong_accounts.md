---
page_title: "Creating SIA-RDP Strong Accounts"
description: |-
  Creates and configures VM secrets (strong accounts) for secure RDP connections to Windows servers.
---

# Motivation

When an end user logs in to a Windows machine (a protected platform resource) using Remote Desktop Access, SIA creates an ephemeral user either on the local machine (in C:\ Users) or on the domain controller depending on how access has been configured. This ephemeral user gives the end user the necessary permissions to perform their work, and the user profile is deleted from the machine when the end user logs out. To provision this ephemeral user, SIA needs to access a strong account (VM secret), which can in turn create the ephemeral users. For more, see https://docs.cyberark.com/ispss-access/latest/en/content/introduction/dpa_strong-account.htm


The following workflow describes how to create and configure VM secrets for SIA-RDP, including various account types and domain configurations.

# Understanding Strong Accounts

## Quick Reference: Choosing the Right Account Type

Use this decision tree to select the correct strong account configuration:

```
┌─────────────────────────────────────────────────────────────────┐
│                 Select Storage Location                         │
└───────────────────────────┬─────────────────────────────────────┘
                            │
              ┌─────────────┴─────────────┐
              │                           │
    Vaulted (Recommended)       Secure Infrastructure Access
     (PCloudAccount)               (ProvisionerUser)
              │                           │
              ▼                           ▼
┌─────────────────────────┐   ┌───────────────────────────────────┐
│  Select Account Type    │   │       Select Account Type         │
└──────┬───────────┬──────┘   └───────┬──────────────┬────────────┘
       │           │                  │              │
    Domain       Local             Domain          Local
       │           │                  │              │
       │           ▼                  │              ▼
       │     ┌───────────┐            │      ┌───────────────┐
       │     │Inputs:    │            │      │Inputs:        │
       │     │- Safe     │            │      │- Name         │
       │     │- Account  │            │      │- User/Pass    │
       │     └───────────┘            │      └───────────────┘
       │                              │
       ▼                              ▼
┌─────────────────────────────────────────────────────────────────┐
│           Enable creation of ephemeral domain users?            │
│                  (Toggle Switch)                                │
└───────────────────────────┬─────────────────────────────────────┘
                            │
              ┌─────────────┴─────────────┐
              │                           │
             YES                          NO
              │                           │
              ▼                           ▼
    ┌────────────────────┐      ┌───────────────────┐
    │ Configure DC       │      │ Standard Domain   │
    │ Settings           │      │ Account           │
    │ (Ephemeral Domain ) │     │                   │
    └────────────────────┘      └───────────────────┘
```

## Account Type Summary

| Account Type | `secret_type` | `account_domain` | Ephemeral Settings | Use Case |
|--------------|---------------|------------------|-------------------|----------|
| **SIA Local Account** | `ProvisionerUser` | `"local"` | Not needed | Standalone/workgroup servers |
| **SIA Domain Account** | `ProvisionerUser` | `"MYDOMAIN"` | Disabled | Domain-joined machines (simple) |
| **SIA Domain Account (Ephemeral Domain Users)** | `ProvisionerUser` | `"MYDOMAIN"` | **Enabled** | Domain-joined with ephemeral users on DC |
| **Vaulted Account** | `PCloudAccount` | Any | Optional | Production with Privilege Cloud |

## Secret Types

### ProvisionerUser (Secure Infrastructure Access)
Credentials stored directly in Idira's secrets service.
- **Best For**: Environments without Privilege Cloud, or development/test environments
- **Requires**: Username and password
- **Options**: Can be configured for local, domain, or domain ephemeral user provisioning

### PCloudAccount (Vaulted)
Reference to credentials stored in Privilege Cloud vault.
- **Best For**: Production environments requiring compliance, password rotation, and centralized management
- **Requires**: Account name and safe name in Privilege Cloud
- **Benefits**: Leverages existing Privilege Cloud policies, automatic password rotation, centralized audit

## Notes (How the provider models secrets)

- **Account Domain**: `account_domain` defaults to `"local"`.
- **`secret_name` for `PCloudAccount`**: the provider schema notes that for `PCloudAccount` the name is auto-generated from the Privilege Cloud account + safe. Keep `secret_name` descriptive in Terraform, but expect the API/provider to derive the actual display name.
- **Ephemeral Domain Users**: When `account_domain` is NOT `"local"`, you can optionally configure ephemeral domain user settings to provision temporary users on a domain controller.

## Account Domain Options

| Domain Type | Example | Use Case |
|-------------|---------|----------|
| `local` | Local administrator | Standalone servers, workgroup machines |
| Domain name | `MYDOMAIN`, `corp.local` | Domain-joined machines using domain credentials |

---

# Workflow

The workflow demonstrates creating strong accounts for different scenarios:
- Local administrator accounts
- Domain administrator accounts
- Accounts with different credential formats

## SIA Local Account

main.tf
```terraform
terraform {
  required_version = ">= 0.13"
  required_providers {
    idsec = {
      source  = "cyberark/idsec"
      version = ">= 0.17"
    }
  }
}

provider "idsec" {
  auth_method = "identity"
  username    = var.idsec_username
  secret      = var.idsec_secret
}

# SIA Local Account
resource "idsec_sia_secrets_vm" "local_admin" {
  secret_name          = var.secret_name
  secret_type          = "ProvisionerUser"
  provisioner_username = var.provisioner_username
  provisioner_password = var.provisioner_password

  # Optional: Account metadata
  account_domain = "local"
}
```

variables.tf
```terraform
variable "idsec_username" {
  description = "Username for the Idsec provider (must have DpaAdmin role)"
  type        = string
}

variable "idsec_secret" {
  description = "Secret/password for the Idsec provider"
  type        = string
  sensitive   = true
}

variable "secret_name" {
  description = "Name of the strong account"
  type        = string
  default     = "LocalAdmin-RDP"
}

variable "provisioner_username" {
  description = "Username for the RDP account"
  type        = string
  default     = "Administrator"
}

variable "provisioner_password" {
  description = "Password for the RDP account"
  type        = string
  sensitive   = true
}

```


---

## SIA Domain Account

main.tf
```terraform
terraform {
  required_version = ">= 0.13"
  required_providers {
    idsec = {
      source  = "cyberark/idsec"
      version = ">= 0.17"
    }
  }
}

provider "idsec" {
  auth_method = "identity"
  username    = var.idsec_username
  secret      = var.idsec_secret
}

# SIA Domain Account
resource "idsec_sia_secrets_vm" "domain_admin" {
  secret_name          = var.secret_name
  secret_type          = "ProvisionerUser"
  provisioner_username = var.provisioner_username
  provisioner_password = var.provisioner_password

  account_domain = var.domain_name
}
```

variables.tf
```terraform
variable "idsec_username" {
  description = "Username for the Idsec provider"
  type        = string
}

variable "idsec_secret" {
  description = "Secret/password for the Idsec provider"
  type        = string
  sensitive   = true
}

variable "secret_name" {
  description = "Name of the strong account"
  type        = string
  default     = "DomainAdmin-RDP"
}

variable "domain_name" {
  description = "Active Directory domain name (e.g., MYDOMAIN, corp.local)"
  type        = string
}

variable "provisioner_username" {
  description = "Username for the domain RDP account"
  type        = string
  default     = "Administrator"
}

variable "provisioner_password" {
  description = "Password for the domain RDP account"
  type        = string
  sensitive   = true
}

```


---

## Vaulted Account

For production environments, reference credentials stored in Privilege Cloud:

main.tf
```terraform
terraform {
  required_version = ">= 0.13"
  required_providers {
    idsec = {
      source  = "cyberark/idsec"
      version = ">= 0.17"
    }
  }
}

provider "idsec" {
  auth_method = "identity"
  username    = var.idsec_username
  secret      = var.idsec_secret
}

# Vaulted Account
resource "idsec_sia_secrets_vm" "pcloud_account" {
  secret_name         = var.secret_name
  secret_type         = "PCloudAccount"
  pcloud_account_name = var.pcloud_account_name
  pcloud_account_safe = var.pcloud_safe_name

  account_domain = var.domain_name
}
```

variables.tf
```terraform
variable "idsec_username" {
  description = "Username for the Idsec provider"
  type        = string
}

variable "idsec_secret" {
  description = "Secret/password for the Idsec provider"
  type        = string
  sensitive   = true
}

variable "secret_name" {
  description = "Name of the strong account"
  type        = string
  default     = "PCloudAdmin-RDP"
}

variable "pcloud_account_name" {
  description = "Account name in Privilege Cloud vault"
  type        = string
}

variable "pcloud_safe_name" {
  description = "Safe name in Privilege Cloud containing the account"
  type        = string
}

variable "domain_name" {
  description = "Domain associated with the account"
  type        = string
}

```


---

## SIA Domain Account (Ephemeral Users)

For environments where ephemeral users are created on a domain controller (instead of on the target machine):

main.tf
```terraform
terraform {
  required_version = ">= 0.13"
  required_providers {
    idsec = {
      source  = "cyberark/idsec"
      version = ">= 0.17"
    }
  }
}

provider "idsec" {
  auth_method = "identity"
  username    = var.idsec_username
  secret      = var.idsec_secret
}

# SIA Domain Account with Ephemeral Users
resource "idsec_sia_secrets_vm" "ephemeral_provisioner" {
  secret_name          = var.secret_name
  secret_type          = "ProvisionerUser"
  provisioner_username = var.provisioner_username
  provisioner_password = var.provisioner_password

  # Account settings - MUST be a domain name, NOT "local"
  account_domain = var.domain_name

  # Enable ephemeral domain user creation - REQUIRED for domain ephemeral users
  enable_ephemeral_domain_user_creation = true

  # Ephemeral domain user settings
  domain_controller_name                = var.domain_controller_name
  domain_controller_netbios             = var.domain_controller_netbios
  domain_controller_use_ldaps           = var.domain_controller_use_ldaps
  domain_controller_enable_certificate_validation = true
  domain_controller_ldaps_certificate   = file("path/to/ldaps-certificate.pem")
  ephemeral_domain_user_location        = var.ephemeral_user_location
  use_winrm_for_https                   = var.use_winrm_https
  winrm_enable_certificate_validation   = true
  winrm_certificate                     = file("path/to/winrm-certificate.pem")
}
```

variables.tf
```terraform
variable "idsec_username" {
  description = "Username for the Idsec provider"
  type        = string
}

variable "idsec_secret" {
  description = "Secret/password for the Idsec provider"
  type        = string
  sensitive   = true
}

variable "secret_name" {
  description = "Name of the strong account"
  type        = string
  default     = "DomainEphemeral-RDP"
}

variable "domain_name" {
  description = "Active Directory domain name (e.g., MYDOMAIN). Cannot be 'local' for ephemeral."
  type        = string
}

variable "provisioner_username" {
  description = "Username for the provisioner account (must have permissions to create users in AD)"
  type        = string
}

variable "provisioner_password" {
  description = "Password for the provisioner account"
  type        = string
  sensitive   = true
}

# Ephemeral domain user configuration
variable "domain_controller_name" {
  description = "FQDN of the domain controller (e.g., dc01.mydomain.local)"
  type        = string
}

variable "domain_controller_netbios" {
  description = "NetBIOS name of the domain (e.g., MYDOMAIN)"
  type        = string
}

variable "domain_controller_use_ldaps" {
  description = "Use LDAPS for secure communication with DC"
  type        = bool
  default     = true
}

variable "ephemeral_user_location" {
  description = "Distinguished name of the OU where ephemeral users are created (e.g., CN=Users,DC=mydomain,DC=local)"
  type        = string
}

variable "use_winrm_https" {
  description = "Use HTTPS for WinRM communication"
  type        = bool
  default     = true
}
```

**Important**: When configuring ephemeral domain users:
- `enable_ephemeral_domain_user_creation` **must** be set to `true`
- `account_domain` **must** be set to a domain name (not `"local"`)
- The provisioner account must have permissions to create/delete users in the specified `ephemeral_domain_user_location`
- Ensure the domain controller is reachable from the SIA connector

### Ephemeral Domain User Attributes Reference

| Attribute | Type | Description |
|-----------|------|-------------|
| `enable_ephemeral_domain_user_creation` | bool | Enable automatic creation of temporary domain users. **Required** for ephemeral domain users. |
| `domain_controller_name` | string | FQDN of the domain controller |
| `domain_controller_netbios` | string | NetBIOS name of the domain |
| `domain_controller_use_ldaps` | bool | Use LDAPS (port 636) instead of LDAP (port 389) |
| `domain_controller_enable_certificate_validation` | bool | Validate the domain controller's SSL certificate |
| `domain_controller_ldaps_certificate` | string | Custom certificate for LDAPS validation (optional) |
| `ephemeral_domain_user_location` | string | Distinguished Name of the OU where users are created |
| `use_winrm_for_https` | bool | Use HTTPS for WinRM communication |
| `winrm_enable_certificate_validation` | bool | Validate the WinRM endpoint's SSL certificate |
| `winrm_certificate` | string | Custom certificate for WinRM validation (optional) |

### Prerequisites for Ephemeral Domain Users

1. **Service Account Permissions**: The provisioner account needs permissions to:
   - Create users in the specified OU
   - Add users to domain group specified in the policy on target machines

3. **OU Configuration**: Create a dedicated OU for ephemeral users with appropriate GPO settings

---

# Username Format Examples

The `provisioner_username` field supports various formats:

| Format | Example | Description |
|--------|---------|-------------|
| Simple | `Administrator` | Account name only (domain from secret_details) |
| UPN | `admin@corp.example.com` | User Principal Name format |
| Down-level | `MYDOMAIN\admin` | Domain\Username format |
| Email-like | `svc_rdp@example.local` | Service account format |

---

# Managing Account Lifecycle

## Rotating Credentials

Update the password by changing the `provisioner_password`:

```terraform
resource "idsec_sia_secrets_vm" "admin_account" {
  secret_name          = "admin-account"
  secret_type          = "ProvisionerUser"
  provisioner_username = "admin@corp.local"
  provisioner_password = var.new_password  # Updated password

  account_domain = "corp.local"
  description    = "Credentials rotated on 2024-01-15"
}
```

---

# Related Resources

- [Creating RDP Target Sets](creating_sia_rdp_target_sets.md) - Associate strong accounts with Windows targets

---

# Additional Information

For more details on the resources used in this workflow:

- **Resource**: [idsec_sia_secrets_vm](https://registry.terraform.io/providers/cyberark/idsec/latest/docs/resources/sia_secrets_vm)
- **Data Source**: [idsec_sia_secrets_vm](https://registry.terraform.io/providers/cyberark/idsec/latest/docs/data-sources/sia_secrets_vm)

