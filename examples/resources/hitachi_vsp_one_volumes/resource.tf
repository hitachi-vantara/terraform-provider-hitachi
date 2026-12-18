#
# Hitachi VSP One Bulk Volume Management (Create / Read / Update / Delete)
#
# The "hitachi_vsp_one_volumes" resource manages multiple volumes — including
# shared ALUA and capacity-saving settings — in a single Terraform resource.
#
# Bulk APIs used internally:
#   CREATE: POST /volumes (per volume) then:
#     - POST /volumes/actions/edit-alua-settings/invoke  (all IDs in one call)
#     - POST /volumes/actions/edit-saving-settings/invoke (all IDs in one call)
#   UPDATE nicknames: POST /volumes/actions/edit-nicknames/invoke (up to 32 per call)
#   UPDATE settings:  POST /volumes/actions/edit-alua-settings/invoke
#                     POST /volumes/actions/edit-saving-settings/invoke
#   DELETE:           POST /volumes/actions/delete/invoke (all IDs in one call)
#
# Resource ID format: "<serial>-<id1>,<id2>,..."
# Import existing volumes with:
#   terraform import hitachi_vsp_one_volumes.imported '810050-10,11'
# Start with resource "hitachi_vsp_one_volumes" "imported" {} for CLI import.
# The empty block is only for import; it cannot be used to plan changes.
# Then inspect terraform state show and configure serial and one volumes block
# per ID in the same order, matching nickname, capacity (MiB), and pool_id.
# Shared settings are not inferred during import; leave them unset to avoid
# changing them, or set them only after verifying the actual values and plan.
# Imported volumes are managed: resource destruction deletes ALL of them.
# Do not manage the same volumes through another Terraform resource.
# For read-only inspection, use the hitachi_vsp_one_volumes data source.
#
# ------------------------------
# About Create Operations
# ------------------------------
#   - nickname, capacity (MiB), and pool_id are required per volume.
#   - alua_setting, capacity_saving, compression_acceleration are optional
#     shared settings applied to every volume after creation.
#   - Partial creation and setting failures can be reported as warnings.
#     Returned IDs are recorded in state, but an error may leave untracked
#     volumes. Inspect the requested nicknames and state before retrying.
#
# ------------------------------
# About Update Operations
# ------------------------------
#   - Reordering blocks preserves IDs by matching existing nicknames.
#     Renames, including multiple renames, are mapped to IDs by position.
#     Apply reordering and renaming separately: if all names change during a
#     reorder, the provider cannot detect it and may rename the wrong volumes.
#     Exchanging existing nicknames is treated as a reorder, not as renames.
#     Block count and nicknames must be known when planning an update.
#     Adding or removing blocks is rejected for an existing resource.
#   - Configured shared settings are applied to ALL managed IDs on updates.
#     Removing a setting from configuration does not reset it on storage.
#     compression_acceleration = false is not sent by this resource; do not
#     rely on it to disable acceleration. Verify the setting on storage.
#   - Changing a volume's capacity or pool_id replaces the entire resource.
#   - Rename failures return errors; some renames may already have succeeded.
#     Shared-setting failures can be warnings. Verify storage before retrying.
#
# ------------------------------
# About Delete Operations
# ------------------------------
#   - Before deleting volumes, ensure none are attached to any servers.
#   - Destroy or replacement deletes all managed volumes. The provider attempts
#     to disconnect server-volume connections before issuing the delete.
#   - keep_lun_config is exposed in the schema, but is not currently passed
#     to the bulk delete API; do not rely on it to retain LUN assignments.
#   - Choose a valid pool ID for each example; these examples are alternatives
#     and should not all be applied unchanged.
#

# -----------------------------------------------------------------------
# Example 1: FC volumes with ALUA enabled and deduplication+compression
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_volumes" "prod_volumes" {
  serial = var.serial_number

  # Shared settings — applied to ALL volumes via one bulk API call each
  alua_setting             = "ENABLED"
  capacity_saving          = "DEDUPLICATION_AND_COMPRESSION"
  compression_acceleration = true

  volumes {
    nickname = "prod-vol-01"
    capacity = 1024 # MiB
    pool_id  = 0
  }
  volumes {
    nickname = "prod-vol-02"
    capacity = 1024
    pool_id  = 0
  }
  volumes {
    nickname = "prod-vol-03"
    capacity = 2048
    pool_id  = 0
  }
}

output "prod_volume_ids" {
  description = "IDs of all created production volumes"
  value       = hitachi_vsp_one_volumes.prod_volumes.volume_ids
}

output "prod_volume_count" {
  value = hitachi_vsp_one_volumes.prod_volumes.volume_count
}

output "prod_volume_details" {
  description = "Detailed information for the production volumes"
  value       = hitachi_vsp_one_volumes.prod_volumes.volume_details
}

# -----------------------------------------------------------------------
# Example 2: Volumes with compression only, no ALUA change
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_volumes" "backup_volumes" {
  serial = var.serial_number

  capacity_saving = "COMPRESSION"

  volumes {
    nickname = "backup-vol-01"
    capacity = 512
    pool_id  = 0
  }
  volumes {
    nickname = "backup-vol-02"
    capacity = 512
    pool_id  = 0
  }
  volumes {
    nickname = "backup-vol-03"
    capacity = 512
    pool_id  = 0
  }
  volumes {
    nickname = "backup-vol-04"
    capacity = 512
    pool_id  = 0
  }

}

output "backup_volume_details" {
  description = "Detailed information for the backup volumes"
  value       = hitachi_vsp_one_volumes.backup_volumes.volume_details
}

# -----------------------------------------------------------------------
# Example 3: Volumes only — no shared settings (add settings via update)
# -----------------------------------------------------------------------
resource "hitachi_vsp_one_volumes" "app_volumes" {
  serial = var.serial_number

  volumes {
    nickname = "app-data-01"
    capacity = 4096
    pool_id  = 0
  }
  volumes {
    nickname = "app-data-02"
    capacity = 4096
    pool_id  = 0
  }
}

output "app_volume_ids" {
  value = hitachi_vsp_one_volumes.app_volumes.volume_ids
}

output "app_volume_details" {
  description = "Detailed information for the application volumes"
  value       = hitachi_vsp_one_volumes.app_volumes.volume_details
}
