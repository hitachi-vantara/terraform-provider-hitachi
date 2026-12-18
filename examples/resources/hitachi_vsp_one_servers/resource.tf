#
# Hitachi VSP One Bulk Server Management (Create / Read / Update / Delete)
#
# This resource manages multiple servers in the Hitachi VSP One Block
# Administrator using bulk APIs. Server blocks cannot be added or removed
# after creation; see the update and delete notes below.
#
# Manage HBAs and paths separately using hitachi_vsp_one_server_hba and
# hitachi_vsp_one_server_path. See their examples for bulk-server workflows.
#
# Key Benefits:
#   - Single resource block for multiple servers
#   - Automatic status polling and job management
#   - Partial failure handling (successfully created servers are retained in state)
#
# ------------------------------
# About Create Operations
# ------------------------------
#   - server_nickname is required; set protocol and os_type for each
#     non-reserved server.
#   - Nested hbas and paths are not supported for new servers.
#   - A partial failure returns an error and records returned server IDs.
#     Storage may create servers without returning their IDs. After any failed
#     create, check storage for all requested nicknames and recover any
#     untracked servers before retrying or replacing.
#
# ------------------------------
# About Read Operations
# ------------------------------
#   - Computed server details are refreshed from storage on each plan/apply.
#     Nested server inputs are not refreshed for drift detection.
#   - A failed server read fails the operation without discarding state.
#   - Server count is recomputed automatically.
#
# ------------------------------
# About Update Operations
# ------------------------------
#   - Increasing count adds only the new servers; reducing count is rejected.
#   - Count increases preserve existing nickname padding, including 9 to 10.
#     Change count separately from other settings.
#   - Adding/removing server blocks or changing index ranges is rejected.
#   - Server blocks can be reordered by nickname. Reorder and rename in
#     separate applies; multiple simultaneous block renames are rejected.
#     Exchanging existing nicknames is treated as a reorder, not as renames.
#   - Nickname, OS type, and nonempty OS option changes update existing
#     servers. Expanded nicknames retain their existing numeric suffixes.
#   - This provider rejects protocol and reservation changes, and clearing OS
#     type or options, during planning when values are known; unknown values
#     are checked during apply. Change attributes separately from HBAs and paths.
#   - Existing nested HBAs and paths remain in state but cannot be changed.
#     Do not manage the same relationship in more than one resource.
#   - The separate relationship resources cannot import existing relationships.
#     Removing legacy nested configuration is rejected; no automatic transfer
#     of ownership is supported. Preserve it and manage only new relationships
#     separately. Inspect storage and plan carefully before any manual migration.
#
# ------------------------------
# About Delete Operations
# ------------------------------
#   - Before deleting servers, ensure none have volume attachments.
#   - All managed servers and their associated paths are removed.
#   - Set keep_lun_config = true to preserve LUN assignments on delete.
#
# Resource ID format: "<serial>-<id1>,<id2>,..."
# Example: "810050-10,11,12,13,14"
#

# -----------------------------------------------------------------------
# The examples are alternatives; choose the ones you need and replace placeholder
# serials, nicknames, initiators, and ports with values valid for your storage.
#
# Example 1: FC servers
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_servers" "fc_servers" {
  serial = var.serial_number

  servers {
    server_nickname = "fc-host-01"
    protocol        = "FC"
    os_type         = "Linux"

  }
  servers {
    server_nickname = "fc-host-02"
    protocol        = "FC"
    os_type         = "Linux"

  }
}

output "fc_servers" {
  description = "IDs and nicknames of the created FC servers"
  value       = hitachi_vsp_one_servers.fc_servers.created_servers
}

output "fc_servers_details" {
  description = "Detailed information for the created FC servers"
  value       = hitachi_vsp_one_servers.fc_servers.data[0].servers
}

# -----------------------------------------------------------------------
# Example 2: iSCSI servers
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_servers" "iscsi_servers" {
  serial = var.serial_number

  servers {
    server_nickname = "iscsi-host-01"
    protocol        = "iSCSI"
    os_type         = "Windows"

  }
  servers {
    server_nickname = "iscsi-host-02"
    protocol        = "iSCSI"
    os_type         = "Windows"

  }
}

output "iscsi_servers_details" {
  description = "Detailed information for the created iSCSI servers"
  value       = hitachi_vsp_one_servers.iscsi_servers.data[0].servers
}

# -----------------------------------------------------------------------
# Example 3: Mixed FC + iSCSI servers without nested relationships
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_servers" "mixed_servers" {
  serial = var.serial_number

  servers {
    server_nickname = "prod-fc-linux"
    protocol        = "FC"
    os_type         = "Linux"
  }
  servers {
    server_nickname = "prod-iscsi-win"
    protocol        = "iSCSI"
    os_type         = "Windows"
  }
}

output "mixed_servers_details" {
  description = "Detailed information for the created mixed-protocol servers"
  value       = hitachi_vsp_one_servers.mixed_servers.data[0].servers
}

# -----------------------------------------------------------------------
# Example 4: Servers only (manage new relationships separately)
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_servers" "bare_servers" {
  serial = var.serial_number

  servers {
    server_nickname = "app-01"
    protocol        = "iSCSI"
    os_type         = "Linux"
  }
  servers {
    server_nickname = "app-02"
    protocol        = "iSCSI"
    os_type         = "Linux"
  }
  servers {
    server_nickname = "app-03"
    protocol        = "iSCSI"
    os_type         = "Linux"
  }
}

output "bare_servers" {
  description = "IDs and nicknames of the provisioned app servers"
  value       = hitachi_vsp_one_servers.bare_servers.created_servers
}

output "bare_servers_details" {
  description = "Detailed information for the provisioned app servers"
  value       = hitachi_vsp_one_servers.bare_servers.data[0].servers
}

# -----------------------------------------------------------------------
# Example 5: Import existing servers
#
# Use a separate Terraform directory for this example and configure its provider.
# With the current importer, an empty resource can be used for CLI import:
#
#   resource "hitachi_vsp_one_servers" "imported" {}
#   terraform import hitachi_vsp_one_servers.imported '810050-249,250'
#   terraform state show hitachi_vsp_one_servers.imported
#
# The empty block does not pass terraform validate or plan. Before planning,
# replace it with a block matching the imported state, including serial and one
# servers block per server in the same order as the import ID. Match nicknames,
# protocol, OS options, reservation, HBAs, and paths; the following is a template.
# Existing HBAs and paths are read into the imported server blocks, including
# empty lists when none exist. Avoid double ownership; changes to nested
# relationships after import are rejected.
# Review the full plan before applying. Never apply the placeholder values.
# Imported servers are managed: destroying the resource deletes all of them.
# To view servers without managing them, use the hitachi_vsp_one_servers data source.
# -----------------------------------------------------------------------
# resource "hitachi_vsp_one_servers" "imported" {
#   serial = var.serial_number
#   servers {
#     server_nickname = "existing-server-1"
#     protocol        = "iSCSI"
#     os_type         = "Linux"
#   }
#   servers {
#     server_nickname = "existing-server-2"
#     protocol        = "iSCSI"
#     os_type         = "Linux"
#   }
# }
#
# output "imported_servers" {
#   value = hitachi_vsp_one_servers.imported.data[0].servers
# }

# -----------------------------------------------------------------------
# Example 6: Bulk-create using count
#
# A single server block with count = N expands into N servers with
# zero-padded numeric suffixes. Padding width is determined by the largest
# index in the range.
#
#   count = 3  →  WebServer_1, WebServer_2, WebServer_3   (end=3, 1-digit)
#   count = 12 →  WebServer_01 … WebServer_12             (end=12, 2-digit)
#
# New servers cannot specify nested hbas or paths at any count.
# Count increases preserve existing names and their original padding width.
# Decreases fail without deleting existing servers.
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_servers" "web_servers" {
  serial = var.serial_number

  servers {
    server_nickname = "WebServer"
    count           = 3
    protocol        = "iSCSI"
    os_type         = "Linux"
  }
}

output "web_servers" {
  description = "Full details of expanded WebServer_1 … WebServer_3"
  value       = hitachi_vsp_one_servers.web_servers.data[0].servers
}

# -----------------------------------------------------------------------
# Example 7: Bulk-create using start_index + end_index
#
# Generates servers AppServer_05 … AppServer_10 (2-digit padding because
# end_index = 10 is two digits).
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_servers" "app_servers_range" {
  serial = var.serial_number

  servers {
    server_nickname = "AppServer"
    start_index     = 5
    end_index       = 10
    protocol        = "FC"
    os_type         = "Linux"
  }
}

output "app_servers" {
  description = "Full details of expanded AppServer_05 … AppServer_10"
  value       = hitachi_vsp_one_servers.app_servers_range.data[0].servers
}

# -----------------------------------------------------------------------
# Example 8: Bulk-create using start_index + count
#
# start_index = 5, count = 3  →  resolves to end_index = 7
# Generates DbServer_5, DbServer_6, DbServer_7 (1-digit padding).
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_servers" "db_servers_offset" {
  serial = var.serial_number

  servers {
    server_nickname = "DbServer"
    start_index     = 5
    count           = 3
    protocol        = "iSCSI"
    os_type         = "Linux"
  }
}

output "db_servers" {
  description = "Full details of expanded DbServer_5, DbServer_6, DbServer_7"
  value       = hitachi_vsp_one_servers.db_servers_offset.data[0].servers
}
