#
# Hitachi VSP One Volume–Server Connections Management
#
# This section defines a resource block that creates and manages connections
# between volumes and servers in Hitachi storage systems through the
# Virtual Storage Platform One Block Administrator.
#
# The "hitachi_vsp_one_volume_server_connection" resource allows you to attach
# one or more volumes to one or more servers, enabling automated configuration
# and management of volume–server mappings.
#
# `serial` and `server_ids` are required. Specify exactly one of `volume_ids`
# or `volume_id_hexes`. Every selected volume is connected to every selected
# server; the example below creates four volume/server pairs.
#
# Changes to the lists can add or remove pairs; destroy detaches managed pairs.
# This resource does not support import. Do not manage the same connection in
# multiple resources. Replace the placeholder IDs and inspect the plan before
# applying; the servers and volumes must already exist and be suitable to attach.
# A failed attach can leave partial connections without Terraform state. Check
# each volume/server pair on storage before retrying; import is not supported.
#

resource "hitachi_vsp_one_volume_server_connection" "connections" {
  serial     = var.serial_number
  server_ids = [9, 10]
  volume_ids = [6078, 6079]
  # or
  # volume_id_hexes = ["0X17BE", "0X17BF"]

}

output "connections" {
  value = resource.hitachi_vsp_one_volume_server_connection.connections.connections_info
}
