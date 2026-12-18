# Release notes: Hitachi Virtual Storage Platform One Block Storage Provider for HashiCorp Terraform 2.5

Version 2.5 adds support for SVOS 10.5.4 on the VSP One Block 20 series and
bulk provisioning of servers and volumes. It also improves error handling and
includes minor bug fixes.

## What's new

### VSP One Block compatibility

- Supports SVOS 10.5.4 on VSP One Block 24, 26, and 28.
- Provides limited support for VSP One Block 85.

See the [hardware requirements](README.md#hardware-requirements) for supported
systems and firmware versions.

### Bulk provisioning

- **Bulk servers:** Use [`hitachi_vsp_one_servers`](docs/resources/vsp_one_servers.md)
  to create and manage multiple servers in one Terraform resource. Server
  definitions can use individual blocks or expand a block using `count` or an
  index range. Existing servers can be imported, and supported nickname and OS
  settings can be updated.
- **Bulk volumes:** Use [`hitachi_vsp_one_volumes`](docs/resources/vsp_one_volumes.md)
  to create and manage multiple volumes in one Terraform resource, import
  existing volumes, update nicknames, and apply shared ALUA and capacity-saving
  settings. Volume creation is performed per volume; shared settings use bulk APIs.
- **Server relationships:** Use
  [`hitachi_vsp_one_server_hba`](docs/resources/vsp_one_server_hba.md) and
  [`hitachi_vsp_one_server_path`](docs/resources/vsp_one_server_path.md)
  to manage HBAs and paths separately from bulk server creation. Requests with
  multiple servers use the respective bulk API.

See the linked resource documentation for import instructions, supported
updates, and additional limitations.

### Modules for bulk provisioning

**New resources**

- [`hitachi_vsp_one_servers`](docs/resources/vsp_one_servers.md)
- [`hitachi_vsp_one_volumes`](docs/resources/vsp_one_volumes.md)

**Related existing resources**

- [`hitachi_vsp_one_server_hba`](docs/resources/vsp_one_server_hba.md) — manage server HBAs.
- [`hitachi_vsp_one_server_path`](docs/resources/vsp_one_server_path.md) — manage server paths.

**Related existing data sources**

- [`hitachi_vsp_one_server_hba`](docs/data-sources/vsp_one_server_hba.md) — query a server HBA.
- [`hitachi_vsp_one_server_hbas`](docs/data-sources/vsp_one_server_hbas.md) — query server HBAs.
- [`hitachi_vsp_one_server_path`](docs/data-sources/vsp_one_server_path.md) — query server paths.

## Known issues

| Defect ID | Problem | Workaround |
|-----------|---------|------------|
| UCT-220 | Terraform operations may return HTTP 503 Service Unavailable when the service is temporarily busy. | Wait a few minutes, then retry the request. |
| UCT-222 | The `hitachi_vosb_storage_drives` module may report `vendor_name` as `N/A` when a valid vendor name cannot be obtained. | No workaround is currently available. |
| UCT-431 | VSP One Block 85 storage capacity may be reported as `0` due to a microcode issue. | No workaround is currently available; a future microcode release is planned to address the issue. |
| UCT-864 | The `include_cache_info = true` input is not supported by the `hitachi_vsp_dynamic_pools` and `hitachi_vsp_parity_groups` data sources. | No workaround is currently available. |
