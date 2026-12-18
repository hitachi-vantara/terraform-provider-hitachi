#
# Hitachi VSP One Server HBA Management (Add / Remove HBA Information)
#
# This example demonstrates how to manage Host Bus Adapters (HBAs) for one or more
# servers in the Hitachi Virtual Storage Platform One Block Administrator using Terraform.
#
# The "hitachi_vsp_one_server_hba" resource allows you to add HBA information
# (such as Fibre Channel WWN or iSCSI initiator name) to a list of servers. The same
# resource serves both single-server and multi-server usage:
#   - When a single server is specified, the single-server API is used.
#   - When multiple servers are specified, the bulk API is used automatically.
# This resource does not support Terraform import. To inspect existing HBAs
# without managing them, use the hitachi_vsp_one_server_hbas data source.
# Applying this resource adds HBAs; destroying it removes the configured HBAs.
# Changes to server or HBA inputs replace the resource, potentially removing
# and re-adding relationships. Inspect the plan before applying.
# A failed add can leave HBAs on some servers without a resource in state.
# Inspect every target on storage before retrying; import is not supported.
# Do not manage the same HBA in multiple Terraform resources. The per-server
# readback includes all HBAs on that server, not just those in this resource.
# Replace example IDs and initiators with values valid for your
# environment; do not run the examples against production objects unchanged.
# For matching path management, see the hitachi_vsp_one_server_path resource
# documentation in docs/resources/vsp_one_server_path.md.
#
# ------------------------------
# Resource Arguments
# ------------------------------
# - serial: Serial number of the storage system (Required)
# - servers: List of servers to add HBAs to (Required, Min: 1)
#   - server_id: The ID of the server to which the HBAs will be added (Required)
#   - hbas: List of HBAs to add to the server (Required, Min: 1)
#     - hba_wwn: HBA World Wide Name (Optional)
#     - iscsi_name: iSCSI initiator name (Optional)
#
# ------------------------------
# Resource Attributes
# ------------------------------
# - id: The ID of this resource
# - servers_hba_info: Per-server HBA information read back from the storage system
#   - server_id: Server ID
#   - server_hba_count: Total number of HBAs on the server
#   - server_hba_info: List of server HBA information
#
# Note: Either hba_wwn or iscsi_name must be specified for each HBA block.
#

# Each example below is independent; copy the resource and its matching output.
# The bulk-server workflow also requires its server and locals blocks below.
# Single-server usage: add an HBA to one server.
# Because only one server is specified, the single-server API is used.
# Replace server_id with an existing FC server ID.
resource "hitachi_vsp_one_server_hba" "single" {
  serial = var.serial_number

  servers {
    server_id = 11

    hbas {
      hba_wwn = "500143802426b1c0"
    }
  }
}

output "single_server_hba_info" {
  description = "HBA information for the single-server resource"
  value       = hitachi_vsp_one_server_hba.single.servers_hba_info
}

# Multi-server usage: add HBAs to multiple servers in one resource.
# Because more than one server is specified, the bulk API is used automatically.
# Replace both server IDs with existing FC and iSCSI server IDs.
resource "hitachi_vsp_one_server_hba" "multiple" {
  serial = var.serial_number

  servers {
    server_id = 11

    hbas {
      hba_wwn = "500143802426b1c1"
    }
  }

  servers {
    server_id = 12

    hbas {
      iscsi_name = "iqn.1991-05.com.microsoft:server01.example.com"
    }
  }
}

output "multiple_servers_hba_info" {
  description = "HBA information for the multi-server resource"
  value       = hitachi_vsp_one_server_hba.multiple.servers_hba_info
}

# Bulk-server workflow: the following server resources are prerequisites for
# this example. The first uses individual blocks; the second uses count.
# These examples are alternatives to the examples above, not a single deployment.
# Replace serial, nicknames, and initiators with values for your storage.
resource "hitachi_vsp_one_servers" "workflow_blocks" {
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

resource "hitachi_vsp_one_servers" "workflow_count" {
  serial = var.serial_number

  servers {
    server_nickname = "WebServer"
    count           = 2
    protocol        = "iSCSI"
    os_type         = "Linux"
  }
}

output "workflow_block_servers_details" {
  description = "Detailed information for servers created from individual blocks"
  value       = hitachi_vsp_one_servers.workflow_blocks.data[0].servers
}

output "workflow_count_servers_details" {
  description = "Detailed information for count-expanded servers"
  value       = hitachi_vsp_one_servers.workflow_count.data[0].servers
}

# Replace values with each host's actual initiator. Keys must match the server
# nicknames, including generated suffixes and padding. Add entries before
# increasing count; a missing key fails rather than selecting another host.
locals {
  workflow_initiators = {
    "app-01"      = "iqn.1991-05.com.example:app-01"
    "app-02"      = "iqn.1991-05.com.example:app-02"
    "WebServer_1" = "iqn.1991-05.com.example:web-1"
    "WebServer_2" = "iqn.1991-05.com.example:web-2"
  }
  workflow_servers = concat(
    hitachi_vsp_one_servers.workflow_blocks.created_servers,
    hitachi_vsp_one_servers.workflow_count.created_servers,
  )
}

# Each entry uses its own ID and a nickname-matched initiator. Multiple server
# entries use the bulk HBA API; returned ID order does not determine the mapping.
# Changes to the server list replace this resource and may disrupt connectivity.
resource "hitachi_vsp_one_server_hba" "workflow" {
  serial = var.serial_number

  dynamic "servers" {
    for_each = local.workflow_servers
    content {
      server_id = servers.value.server_id
      hbas {
        iscsi_name = local.workflow_initiators[servers.value.nickname]
      }
    }
  }
}

output "workflow_hba_info" {
  value = hitachi_vsp_one_server_hba.workflow.servers_hba_info
}
