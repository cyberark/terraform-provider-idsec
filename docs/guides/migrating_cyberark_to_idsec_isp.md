---
page_title: "Migrating from the CyberArk Provider to Idsec (ISP Authentication)"
description: |-
  Migrate resources from the legacy cyberark provider to the idsec provider using ISP authentication
---

# Migrating from the CyberArk Provider to Idsec (ISP Authentication)

## Overview

The migration removes ("forgets") the old resource addresses from the Terraform state without destroying the infrastructure. It then re-imports them by ID under the new `idsec` resource types.

This guide covers the ISP flow (Secrets Hub + Privilege Cloud). If your Safes and accounts are managed through PVWA on PAM Self-Hosted, follow [Migrating to Idsec (ISP and PVWA Authentication)](migrating_cyberark_to_idsec_isp_pvwa.md) instead.

## Resource mappings

Full definitions of the resources, data sources and attributes are in the [Terraform registry provider documentation](https://registry.terraform.io/providers/cyberark/idsec/latest/docs).

### ISP Provider (SecretsHub + PCloud)

| Legacy (`cyberark`) | New (`idsec`) | Import ID format | Notes |
| --- | --- | --- | --- |
| `cyberark_safe` | `idsec_pcloud_safe` | `<safe_id>` (safe name, URL-encoded) | 1 resource -> safe + members |
| embedded `cyberark_safe` member | `idsec_pcloud_safe_member.<resource_name>["<name>"]` | `<safe_id>:<member_name>` | colon-composite ID; keyed by member name |
| `cyberark_db_account`, `cyberark_aws_account`, `cyberark_azure_account` | `idsec_pcloud_account` | `<account_id>` | `sm_manage` -> `automatic_management_enabled`; all accounts re-use the same resource |
| `cyberark_aws_secret_store` | `idsec_sechub_secret_store` | `<store_id>` | typed per-cloud -> generic `type` + `data{}` + behaviors |
| `cyberark_sync_policy` | `idsec_sechub_sync_policy` | `<policy_id>` | flat -> nested `source{}` / `target{}` / `filter{}` / `transformation{}` |


## Recommended approach: `removed` and `import` blocks

The steps in [Migration steps](#migration-steps) use the `removed` and `import` blocks. See the prerequisites for the required Terraform version.

### Why not `terraform state replace-provider`?

`terraform state replace-provider` (the "just swap the provider" move) only rewrites the provider reference on existing state entries — it keeps each resource's **type name and schema identical**. It can't be used here because the `cyberark` -> `idsec` migration changes both:

- **Resource type names differ.** `cyberark_safe` -> `idsec_pcloud_safe`, `cyberark_aws_secret_store` -> `idsec_sechub_secret_store`, `cyberark_sync_policy` -> `idsec_sechub_sync_policy`, etc. `replace-provider` has no mechanism to rename the type; it would leave state pointing at `cyberark_safe` under the `idsec` provider, which `idsec` doesn't implement.
- **Schemas differ.** Even where a concept maps 1:1, the attribute shapes are different — flat `source_id` / `target_id` / `transformation` (string) become nested `source{}` / `target{}` / `transformation{}`, and a typed `cyberark_aws_secret_store` becomes a generic `type` + `data{}` store. `replace-provider` copies attribute values verbatim; mismatched schemas would produce invalid state.
- **Cardinality changes.** The biggest blocker: one `cyberark_safe` (with an embedded member) becomes **two** `idsec` resources — `idsec_pcloud_safe` + N × `idsec_pcloud_safe_member`. `replace-provider` is strictly 1:1 per state entry; it can't split one object into two addresses.

## Alternative: migration script

You can also perform the migration with a script like this one:

```bash
# Set these for your environment.
VAR_FILE=terraform.tfvars
IMPORT_OPTS=(-var-file="$VAR_FILE")

echo "==> Removing legacy addresses from state (safe to re-run if already removed)"
for addr in \
  cyberark_safe.test_safe \
  cyberark_db_account.<some_resource_name> \
  cyberark_aws_secret_store.<some_resource_name> \
  cyberark_sync_policy.sync_policy \
  time_sleep.wait_after_safe ....
do
  terraform state rm "$addr" || true
done

echo "==> Importing idsec resources (dependency order)"
# cyberark_safe.test_safe safe_name -> idsec_pcloud_safe.acc_test_safe (import by safe_id)
terraform import "${IMPORT_OPTS[@]}" idsec_pcloud_safe.<safe_resource_name> <import_id_for_the_resource> # for safes the id is the safename

# cyberark_safe embedded member -> idsec_pcloud_safe_member.<member_resource_name>["<member_name>"]
terraform import "${IMPORT_OPTS[@]}" 'idsec_pcloud_safe_member.<member_resource_name>["<member_name>"]' <import_id_for_the_resource>

# cyberark_db_account.pcloud_account id 772_3
terraform import "${IMPORT_OPTS[@]}" idsec_pcloud_account.<account_resource_name> <import_id_for_the_resource>

# cyberark_aws_secret_store.test_store[0] id store-2bfcb1aa-...
terraform import "${IMPORT_OPTS[@]}" idsec_sechub_secret_store.<store_resource_name> <import_id_for_the_resource>

# cyberark_sync_policy.sync_policy id policy-eb4541a4-...
terraform import "${IMPORT_OPTS[@]}" idsec_sechub_sync_policy.<sync_policy_resource_name> <import_id_for_the_resource>

echo "==> Done. Verify with: terraform plan -var-file=$VAR_FILE"
```

## Migration steps

### Prerequisites

- Terraform 1.11.0 or later.
- Infrastructure that is already managed by the legacy CyberArk Terraform provider.
- Version 0.3.10 or later of the legacy `cyberark` provider. Earlier versions crash when they read a sync policy that has a `PAM_SAFE` filter, which breaks the [rollback](#rollback-manual). See [Use a legacy provider version that can read your sync policies](#use-a-legacy-provider-version-that-can-read-your-sync-policies).

Check the version before you start. If you use an earlier version, set the version constraint in the `cyberark` block of your legacy configuration to `>= 0.3.10` and run `terraform init -upgrade`. Then run `terraform plan` to confirm that Terraform can read your existing resources, before you continue with Step 1.

**`variables.tf`**

```hcl
variable "idsec_username" {
  type = string
}

variable "idsec_secret" {
  type      = string
  sensitive = true
}

variable "tenant_name" {
  description = "Identity subdomain for ISPSS auth"
  type        = string
}

variable "domain" {
  description = "Privilege Cloud and Secrets Hub subdomain prefix "
  type        = string
}

variable "name" {
  description = "The name of the sync policy to create"
  type        = string
}

variable "description" {
  description = "Description of the sync policy"
  type        = string
}

variable "pcloud_sec_store_id" {
  description = "The id of the PCloud secret store (sync policy source)"
  type        = string
}

variable "safe_name" {
  description = "The name prefix of the safe to create (a random suffix is appended)"
  type        = string
}

variable "members" {
  description = "List of members; only the first entry is used for cyberark_safe seed member"
  type = list(object({
    name           = string
    member_type    = string
    permission_set = string
    permissions = optional(object({
      list_accounts               = bool
      view_safe_members           = bool
      access_without_confirmation = bool
      retrieve_accounts           = bool
    }))
  }))
}

variable "retention_days" {
  description = "Number of days of retention for the safe"
  type        = number
}

variable "target_store_name" {
  description = "The name of the target secret store"
  type        = string
}

variable "target_store_description" {
  description = "Description of the target secret store"
  type        = string
}

# cyberark_aws_secret_store had no type attribute; it always created an AWS_ASM store.
variable "target_store_type" {
  description = "The type of the target secret store (e.g. AWS_ASM); only AWS_ASM is supported in this legacy example"
  type        = string
  default     = "AWS_ASM"
}

# No legacy equivalent. A store created by cyberark_aws_secret_store is always a target.
variable "target_store_behaviors" {
  type    = list(string)
  default = ["SECRETS_TARGET"]
}

# No legacy equivalent; the idsec sync policy takes the transformation as a nested block.
variable "transformation_predefined" {
  type     = string
  default  = null
  nullable = true
}

variable "target_store_data_account_alias" {
  description = "AWS: The alias of the AWS account for the target store"
  type        = string
}

variable "target_store_data_account_id" {
  description = "AWS: The 12-digit account ID for the target store"
  type        = string
}

variable "target_store_data_region" {
  description = "AWS: The region ID for the target store"
  type        = string
}

variable "target_store_data_role_name" {
  description = "AWS: The IAM role name used to allow Secrets Hub to manage secrets"
  type        = string
}

variable "authentication_data_method" {
  description = "Used only by the idsec secret store (data.authentication_method). No legacy equivalent"
  type        = string
}

variable "pcloud_db_account_name" {
  description = "PCloud: custom account name for the MySQL credential object in the safe"
  type        = string
}

variable "pcloud_db_account_username" {
  description = "PCloud: database username on the credential object"
  type        = string
}

variable "pcloud_db_account_platform" {
  description = "PCloud: management platform for the database credential (e.g. MySqlServer)"
  type        = string
}

variable "pcloud_db_account_address" {
  description = "PCloud: host or IP of the MySQL server"
  type        = string
}

variable "pcloud_db_account_secret" {
  description = "PCloud: database password for the credential object"
  type        = string
  sensitive   = true
}

variable "pcloud_db_port" {
  description = "PCloud: MySQL connection port"
  type        = string
}

variable "pcloud_db_name" {
  description = "PCloud: database name"
  type        = string
}

variable "pcloud_db_dsn" {
  description = "PCloud: database data source name"
  type        = string
}
```

An example of Cyberark Provider resources:

**`resource_legacy_cyberark.tf`**

```hcl
terraform {
  required_providers {
    cyberark = {
      source  = "registry.terraform.io/cyberark/cyberark"
      version = ">= 0.3.10" # <- 0.3.10 is the minimum version that can read sync policies with a PAM_SAFE filter
    }
    time = {
      source  = "hashicorp/time"
      version = "~> 0.11"
    }
  }
}

provider "cyberark" {
  tenant        = var.tenant_name
  domain        = var.domain
  client_id     = var.idsec_username
  client_secret = var.idsec_secret
}

resource "cyberark_safe" "test_safe" {
  safe_name   = var.safe_name
  safe_desc   = "A test safe for sync policy acceptance tests"
  member      = var.members[0].name
  member_type = lower(var.members[0].member_type)
  # Literal required: cyberark provider ValidateConfig runs before var.* is resolved.
  permission_level = "full"
  retention        = var.retention_days
  purge            = false
}

resource "time_sleep" "wait_after_safe" {
  depends_on       = [cyberark_safe.test_safe]
  create_duration  = "5s"
  destroy_duration = "1s"
}

# secret_name_in_secret_store is update-only (PASWS125E if set on create); add after first apply if needed.
resource "cyberark_db_account" "pcloud_account" {
  name             = var.pcloud_db_account_name
  address          = var.pcloud_db_account_address
  username         = var.pcloud_db_account_username
  platform         = var.pcloud_db_account_platform
  safe             = cyberark_safe.test_safe.safe_name
  secret           = var.pcloud_db_account_secret
  sm_manage        = false
  sm_manage_reason = "No CPM Associated with Safe."
  db_port          = var.pcloud_db_port
  db_dsn           = var.pcloud_db_dsn
  dbname           = var.pcloud_db_name
  depends_on       = [time_sleep.wait_after_safe]
}

resource "time_sleep" "wait_after_pcloud_account" {
  depends_on       = [cyberark_db_account.pcloud_account]
  create_duration  = "5s"
  destroy_duration = "1s"
}

resource "cyberark_aws_secret_store" "test_store" {
  count              = var.target_store_type == "AWS_ASM" ? 1 : 0
  name               = var.target_store_name
  description        = var.target_store_description
  aws_account_alias  = var.target_store_data_account_alias
  aws_account_id     = var.target_store_data_account_id
  aws_account_region = var.target_store_data_region
  aws_iam_role       = var.target_store_data_role_name
}

resource "time_sleep" "wait_after_secret_store" {
  depends_on = [
    cyberark_aws_secret_store.test_store,
  ]
  create_duration  = "5s"
  destroy_duration = "5s"
}

resource "cyberark_sync_policy" "sync_policy" {
  name           = var.name
  description    = var.description
  safe_name      = cyberark_safe.test_safe.safe_name
  source_id      = var.pcloud_sec_store_id
  target_id      = cyberark_aws_secret_store.test_store[0].id
  transformation = "password_only_plain_text"

  lifecycle {
    ignore_changes = [
      # The cyberark provider cannot read transformation from the API, so we ignore it to prevent perpetual diffs.
      transformation,
    ]
  }

  depends_on = [
    time_sleep.wait_after_pcloud_account,
    time_sleep.wait_after_secret_store,
  ]
}

resource "time_sleep" "wait_after_sync_policy" {
  depends_on       = [cyberark_sync_policy.sync_policy]
  create_duration  = "10s"
  destroy_duration = "30s"
}
```

and define your inputs via `.tfvars` or environment variables.

### Step 1. Back up the state

Before you begin, back up your state, legacy configuration and variable values. You need them to roll back. Rename the legacy configuration file so that Terraform no longer loads it. The new configuration in Step 3 declares the same providers.

For locally stored state:
```bash
cp terraform.tfstate terraform.tfstate.cyberark.backup
mv resource_legacy_cyberark.tf resource_legacy_cyberark.tf.backup
cp terraform.tfvars terraform.tfvars.backup
```
Or take the appropriate backup action for the state for your remote backend.

### Step 2. Collect the resource IDs

To perform the migration, you need the ids of all of the cyberark resources because you will use those to import the resources using the idsec addresses.

```bash
terraform state show cyberark_safe.test_safe | grep -E '^\s+id\s'
terraform state show cyberark_db_account.pcloud_account | grep -E '^\s+id\s'
terraform state show 'cyberark_aws_secret_store.test_store[0]' | grep -E '^\s+id\s'
terraform state show cyberark_sync_policy.sync_policy | grep -E '^\s+id\s'
terraform state show cyberark_safe.test_safe | grep -E 'member\b'
```

Record the safe name, account ID, store ID, policy ID and member name. You use them in `imports.tf` (Step 4).

### Step 3. Create the consolidated configuration

Use the resource mappings, the idsec provider official documentation and this guide to generate the new terraform resource config. Make sure the cyberark provider is still added to the `required_providers` block as you will need it for the `removed` blocks.

An example of what the new config for the `resource_legacy_cyberark.tf`:

**`resource_idsec.tf`**

```hcl
terraform {
  required_providers {
    idsec = {
      source = "registry.terraform.io/cyberark/idsec"
    }
    cyberark = {
      source  = "registry.terraform.io/cyberark/cyberark" # <- you need the legacy provider to remove the old resources in the removed{} block
      version = ">= 0.3.10"                               # <- keep the minimum version from your legacy configuration
    }
    time = {
      source  = "hashicorp/time"
      version = "~> 0.11"
    }
  }
}

# cyberark/time/random are needed only while removed.tf forgets the legacy state.
provider "cyberark" {
  tenant        = var.tenant_name
  domain        = var.domain
  client_id     = var.idsec_username
  client_secret = var.idsec_secret
}

provider "idsec" {
  auth_method = "identity"
  username    = var.idsec_username
  secret      = var.idsec_secret
}

# --- Resources ---
resource "idsec_pcloud_safe" "acc_test_safe" {
  safe_name                = var.safe_name
  description              = "A test safe for sync policy acceptance tests"
  number_of_days_retention = var.retention_days
}

resource "idsec_pcloud_safe_member" "safe_members" {
  for_each       = { for m in var.members : m.name => m }
  safe_id        = idsec_pcloud_safe.acc_test_safe.safe_id
  member_name    = each.value.name
  member_type    = each.value.member_type
  permission_set = each.value.permission_set
}

resource "idsec_pcloud_account" "pcloud_account" {
  name                         = var.pcloud_db_account_name
  platform_id                  = var.pcloud_db_account_platform
  username                     = var.pcloud_db_account_username
  address                      = var.pcloud_db_account_address
  secret                       = var.pcloud_db_account_secret # same value as vault; must NOT be re-pushed
  safe_name                    = idsec_pcloud_safe.acc_test_safe.safe_name
  automatic_management_enabled = false
  manual_management_reason     = "No CPM Associated with Safe."
  platform_account_properties = {
    database = var.pcloud_db_name
    dsn      = var.pcloud_db_dsn
    port     = var.pcloud_db_port
  }
}

resource "idsec_sechub_secret_store" "test_target_store" {
  name        = var.target_store_name
  description = var.target_store_description
  type        = var.target_store_type
  behaviors   = var.target_store_behaviors
  data = {
    account_alias         = var.target_store_data_account_alias
    account_id            = var.target_store_data_account_id
    region_id             = var.target_store_data_region
    role_name             = var.target_store_data_role_name
    authentication_method = var.authentication_data_method
    connection_config = {
      connection_type = "PUBLIC"
    }
  }
}

resource "idsec_sechub_sync_policy" "sync_policy_example" {
  name        = var.name
  description = var.description
  source = {
    id = var.pcloud_sec_store_id
  }
  target = {
    id = idsec_sechub_secret_store.test_target_store.id
  }
  filter = {
    type = "PAM_SAFE"
    data = {
      safe_name = idsec_pcloud_safe.acc_test_safe.safe_name
    }
  }
  transformation = var.transformation_predefined == null ? null : {
    predefined = var.transformation_predefined # <- this field may have a null value in the state created by the legacy provider even if you set a value for it. As the Transformation is created on new sync policy create you can safely ignore the field for the migration.
  }

  lifecycle {
    ignore_changes = [
      # The cyberark provider cannot read transformation from the API, so we ignore it to prevent perpetual diffs.
      transformation,
    ]
  }
}
```

### Step 4. Create `imports.tf`

Define all the resources you want to import in the new idsec provider addresses. You need to use the ids extracted in step 2 for this.

An example of the file will look like so:

**`imports.tf`**

```hcl
import {
  to = idsec_pcloud_safe.acc_test_safe
  id = "<some_safe_name>"
}

import {
  to = idsec_pcloud_safe_member.safe_members["<safe_member e.g. SecretsHub>"]
  id = "<some_safe_name>:<safe_member e.g. SecretsHub>"
}

import {
  to = idsec_pcloud_account.pcloud_account
  id = "<some_account_id>"
}

import {
  to = idsec_sechub_secret_store.test_target_store
  id = "store-<some_uuid>"
}

import {
  to = idsec_sechub_sync_policy.sync_policy_example
  id = "policy-<some_uuid>"
}
```

### Step 5. Create `removed.tf`

Define all the objects you want to stop managing. Please make sure you set `destroy = false` so Terraform will not destroy your infrastructure.

An example of removing the resources for the `resource_legacy_cyberark.tf` looks like this:

**`removed.tf`**

```hcl
removed {
  from = cyberark_safe.test_safe
  lifecycle {
    destroy = false
  }
}

removed {
  from = cyberark_db_account.pcloud_account
  lifecycle {
    destroy = false
  }
}

removed {
  from = cyberark_aws_secret_store.test_store
  lifecycle {
    destroy = false
  }
}

removed {
  from = cyberark_sync_policy.sync_policy
  lifecycle {
    destroy = false
  }
}

removed {
  from = time_sleep.wait_after_safe
  lifecycle {
    destroy = false
  }
}

removed {
  from = time_sleep.wait_after_pcloud_account
  lifecycle {
    destroy = false
  }
}

removed {
  from = time_sleep.wait_after_secret_store
  lifecycle {
    destroy = false
  }
}

removed {
  from = time_sleep.wait_after_sync_policy
  lifecycle {
    destroy = false
  }
}
```

### Step 6. Migration plan (dry run)

Run init to initialize the idsec provider and plan to see what changes Terraform is planning.

```bash
terraform init
terraform plan
```

Review the planned changes carefully before you continue. A successful plan imports the existing objects, forgets the legacy ones, adds nothing and destroys nothing. It ends with a summary like this:

```text
Plan: X to import, 0 to add, Z to change, 0 to destroy.
```

The summary counts only the objects Terraform imports, adds, changes or destroys. It does not count the legacy objects that the `removed` blocks make Terraform forget, so there is no "to forget" figure. Instead, each forgotten object appears in the plan as `# <address> will no longer be managed by Terraform, but will not be destroyed`, and the plan ends with a warning that lists them. Count these entries to confirm that every legacy object you defined in `removed.tf` is included.

The `Z to change` count is not zero. See [Expected in-place updates](#expected-in-place-updates) below.

The warning that lists the objects Terraform stops tracking looks like this:

```text
If you apply this plan, Terraform will discard its tracking information for the following objects, but it will not delete them:
 - time_sleep.wait_after_pcloud_account
 - time_sleep.wait_after_sync_policy
 - time_sleep.wait_after_safe
 - time_sleep.wait_after_secret_store
 - cyberark_aws_secret_store.test_store[0]
 - cyberark_sync_policy.sync_policy
 - cyberark_safe.test_safe
 - cyberark_db_account.pcloud_account

After applying this plan, Terraform will no longer manage these objects. You will need to import them into Terraform to manage them again.
```

#### Expected in-place updates

The plan shows an in-place update (`~ update in-place`) on some imported resources. These updates are expected and are listed under `to change` in the summary. They do not change the object in your environment, and nothing is destroyed or recreated.

- **`idsec_pcloud_account`.** The plan adds a `secret_write_only_hash` attribute. The `secret` attribute is write-only, so the provider cannot read it back from the account. It stores a hash of the value from your configuration, so that it can detect later changes to the secret. The existing secret in the vault is not modified or re-pushed.
- **`idsec_pcloud_safe_member`.** Every field under `permissions` changes to `(known after apply)`. You set `permission_set` in the configuration, and the provider resolves it to the individual permissions only when it applies. The member keeps the permissions it has in the Safe.

If a plan shows an update on any other attribute, or any resource to destroy or replace, stop and compare it with your configuration before you continue.

### Step 7. Apply the migration

Proceed with this step only if you are happy with the planned changes.

```bash
terraform apply
```

The output should have same counts as the plan, no import errors, 0 destroyed.

### Step 8. Verify

To verify that the applied plan was a success re-run another plan and list the resources that terraform manages post-migration.

```bash
terraform plan
terraform state list
```

A successful migration should:

- Show `0 to add`, `0 to destroy` and at most `N to update in place`, where `N` is the number of expected in-place updates described in [Expected in-place updates](#expected-in-place-updates)
- `terraform state list` that has all the resources that you defined

### Step 9. Clean up

Clean up the migration artifacts if you are happy with the changes.

1. Rename the migration files, or delete them if you wish:

   ```bash
   mv imports.tf imports.tf.backup
   mv removed.tf removed.tf.backup
   ```

2. Remove the legacy provider from `resource_idsec.tf`. It was needed only while the `removed` blocks forgot the legacy state. Remove both:
   - the `cyberark` entry in the `required_providers` block
   - the `provider "cyberark" { ... }` block

   Remove both together. If you remove only the `required_providers` entry, `terraform init` fails with `provider registry registry.terraform.io does not have a provider named registry.terraform.io/hashicorp/cyberark`. Without the entry, Terraform resolves the remaining `provider "cyberark"` block to the default `hashicorp` namespace.

   Keep the variables that only the legacy provider used (`tenant_name`, `domain`). The legacy configuration needs them if you roll back.

3. Run `terraform init` so that Terraform drops the legacy provider from the dependency lock file, then run `terraform plan` once more:

   ```bash
   terraform init
   terraform plan
   ```

   The plan must show the same result as in Step 8.

## Rollback (manual)

To roll back, restore the state, the legacy configuration and the tfvars file from the backups you made in Step 1. Then run `terraform init` and `terraform plan` again.

```bash
# Restore the legacy state, configuration and variable values, then plan again.
cp terraform.tfstate.cyberark.backup terraform.tfstate
mv resource_idsec.tf resource_idsec.tf.backup
mv resource_legacy_cyberark.tf.backup resource_legacy_cyberark.tf
# imports.tf and removed.tf are already renamed if you completed Step 9.
[ -f imports.tf ] && mv imports.tf imports.tf.backup
[ -f removed.tf ] && mv removed.tf removed.tf.backup
cp terraform.tfvars.backup terraform.tfvars
terraform init
terraform plan
```
Or take the appropriate action to restore your remote backend state.

### Use a legacy provider version that can read your sync policies

Earlier versions of the legacy `cyberark` provider crash when they refresh a sync policy with a `PAM_SAFE` filter. In that case `terraform plan` stops with `The terraform-provider-cyberark plugin crashed!` and a `nil pointer dereference` in `syncPolicyResource.Read`. The same crash happens on `terraform import` of such a policy. The cause is in the legacy provider and is not related to the rollback steps or to the migration.

The [prerequisites](#prerequisites) require version 0.3.10 or later, which fixes this. If you started the migration on an earlier version, the restored legacy configuration and the dependency lock file (`.terraform.lock.hcl`) can still pin that version. Before you roll back, set the version constraint in the `cyberark` block of `resource_legacy_cyberark.tf` to `>= 0.3.10`, then run `terraform init -upgrade` before the plan. The `-upgrade` flag is required, because a plain `terraform init` keeps the version recorded in the lock file.

Do not use `terraform plan -refresh=false` to get around the crash. It compares the restored state with your configuration but does not read your environment, so Terraform cannot detect changes made outside of Terraform.
