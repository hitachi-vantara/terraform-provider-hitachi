#
# Hitachi VSP One Server Path Management (Create / Delete)
#
# This section defines resource blocks for creating and managing server paths
# in the Hitachi Virtual Storage Platform One Block Administrator.
#
# The "hitachi_vsp_one_server_path" resource manages paths for one or more servers.
# The same resource serves both single-server and multi-server usage:
#   - When a single server is specified, the single-server API is used.
#   - When multiple servers are specified, the bulk API is used automatically.
# This resource does not support Terraform import. To inspect an existing path
# without managing it, use the hitachi_vsp_one_server_path data source.
# Applying this resource adds paths; destroying it removes the configured paths.
# Changes to server or path inputs replace the resource, potentially removing
# and re-adding paths. Inspect the plan before applying.
# A failed add can leave paths on some servers without a resource in state.
# Inspect every target and port on storage before retrying; import is not supported.
# Do not manage the same path in multiple Terraform resources. Readback does
# not fully reconcile every configured port, so verify paths on storage.
# Use existing registered initiators and ports suitable for the server protocol;
# FC ports must have the appropriate port security enabled.
# Replace placeholder IDs, initiators, and ports before applying.
# For HBA management, see the hitachi_vsp_one_server_hba resource
# documentation in docs/resources/vsp_one_server_hba.md.
#
# This resource is designed to work in conjunction with the "hitachi_vsp_one_server"
# resource, providing granular control over path management separate from server
# management for better modularity and state management.
#
# ------------------------------
# Resource Arguments
# ------------------------------
# - serial: Serial number of the storage system (Required)
# - servers: List of server paths to add (Required, Min: 1)
#   - server_id: The ID of the server to add the path to (Required)
#   - hba_wwn: Fibre Channel HBA World Wide Name (Optional)
#   - iscsi_name: iSCSI Qualified Name (Optional)
#   - port_ids: List of ports to associate with the path (Required)
#
# ------------------------------
# Path Types and Validation
# ------------------------------
# FC Paths:
#   - Use "hba_wwn" to specify the Fibre Channel HBA World Wide Name.
#   - Format: "XXXXXXXXXXXXXXXX" (16 hex characters).
#
# iSCSI Paths:
#   - Use "iscsi_name" to specify the iSCSI Qualified Name.
#   - Format: "iqn.yyyy-mm.domain:identifier" (standard IQN format).
#
# Either hba_wwn OR iscsi_name must be specified for each server, but never both.
#

# Each example below is independent; copy the resource and its matching output.
# The bulk-server workflow also requires its server and locals blocks below.
# Single-server usage: create a path on one server.
# Because only one server is specified, the single-server API is used.
resource "hitachi_vsp_one_server_path" "single" {
  serial = var.serial_number

  servers {
    server_id = 11
    hba_wwn   = "500104f00081b201"
    port_ids  = ["CL1-A", "CL1-B"]
  }
}

output "single_server_path_info" {
  description = "Single-server path resource"
  value       = hitachi_vsp_one_server_path.single
}

# Multi-server usage: create paths on multiple servers in one resource.
# Because more than one server is specified, the bulk API is used automatically.
resource "hitachi_vsp_one_server_path" "multiple" {
  serial = var.serial_number

  servers {
    server_id = 11
    hba_wwn   = "500104f00081b202"
    port_ids  = ["CL1-A", "CL3-A"]
  }

  servers {
    server_id  = 12
    iscsi_name = "iqn.1991-05.com.example:server01"
    port_ids   = ["CL2-A", "CL2-B"]
  }
}

output "multiple_servers_path_info" {
  description = "Multi-server path resource"
  value       = hitachi_vsp_one_server_path.multiple
}

# Bulk-server workflow: create servers through individual blocks and count.
# Replace serial, nicknames, initiators, and ports with values for your storage.
# First apply only the server resources. Then register each host's initiator on
# its corresponding server, using the HBA resource documentation or another
# supported method. Finally add the locals, path resource, and output below,
# and review the plan before applying. This path resource does not register HBAs.
#
# These examples are alternatives to the examples above; do not manage the
# same paths in multiple resources.
resource "hitachi_vsp_one_servers" "path_blocks" {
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
}

resource "hitachi_vsp_one_servers" "path_count" {
  serial = var.serial_number

  servers {
    server_nickname = "WebServer"
    count           = 2
    protocol        = "iSCSI"
    os_type         = "Linux"
  }
}

output "path_block_servers_details" {
  description = "Detailed information for servers created from individual blocks"
  value       = hitachi_vsp_one_servers.path_blocks.data[0].servers
}

output "path_count_servers_details" {
  description = "Detailed information for count-expanded servers"
  value       = hitachi_vsp_one_servers.path_count.data[0].servers
}

# Match initiators by nickname, not by returned ID order. Keys must match
# generated suffixes and padding. Add entries before increasing count; missing
# keys fail rather than assigning another host's initiator.
locals {
  path_initiators = {
    "app-01"      = "iqn.1991-05.com.example:app-01"
    "app-02"      = "iqn.1991-05.com.example:app-02"
    "WebServer_1" = "iqn.1991-05.com.example:web-1"
    "WebServer_2" = "iqn.1991-05.com.example:web-2"
  }
  path_servers = concat(
    hitachi_vsp_one_servers.path_blocks.created_servers,
    hitachi_vsp_one_servers.path_count.created_servers,
  )
}

# Each entry uses its own ID and a nickname-matched initiator. Multiple entries
# use the bulk path API. Changing server lists replaces relationship resources
# and may disrupt connectivity; inspect the plan and storage before retrying.
resource "hitachi_vsp_one_server_path" "workflow" {
  serial = var.serial_number

  dynamic "servers" {
    for_each = local.path_servers
    content {
      server_id  = servers.value.server_id
      iscsi_name = local.path_initiators[servers.value.nickname]
      port_ids   = ["CL1-C", "CL2-C"]
    }
  }
}

output "workflow_path_info" {
  value = hitachi_vsp_one_server_path.workflow
}
