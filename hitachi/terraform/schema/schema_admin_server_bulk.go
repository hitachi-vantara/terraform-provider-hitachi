package terraform

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ResourceAdminServersBulkSchema defines the schema for the VSP One bulk servers resource
var ResourceAdminServersBulkSchema = map[string]*schema.Schema{
	"serial": {
		Type:        schema.TypeInt,
		Required:    true,
		ForceNew:    true,
		Description: "Serial number of the storage system.",
	},
	"keep_lun_config": {
		Type:        schema.TypeBool,
		Optional:    true,
		Default:     false,
		Description: "When true, keep LUN assignments when deleting servers.",
	},
	"servers": {
		Type:        schema.TypeList,
		Required:    true,
		Description: "List of servers to create in bulk.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"server_nickname": {
					Type:        schema.TypeString,
					Required:    true,
					Description: "Server nickname (must be unique). Updates preserve expanded nickname suffixes.",
				},
				"protocol": {
					Type:        schema.TypeString,
					Optional:    true,
					Default:     "iSCSI",
					Description: "Protocol: FC or iSCSI. Default: iSCSI. Cannot be changed after creation.",
				},
				"os_type": {
					Type:        schema.TypeString,
					Optional:    true,
					Description: "OS type. Valid values: Linux, HP-UX, OpenVMS, Solaris, AIX, VMware, Windows. Cannot be cleared after creation.",
				},
				"os_type_options": {
					Type:        schema.TypeList,
					Optional:    true,
					Elem:        &schema.Schema{Type: schema.TypeInt},
					Description: "OS type option list. Cannot be cleared after creation.",
				},
				"is_reserved": {
					Type:        schema.TypeBool,
					Optional:    true,
					Default:     false,
					Description: "If true, reserve server capacity. Default: false. Cannot be changed after creation.",
				},
				"count": {
					Type:        schema.TypeInt,
					Optional:    true,
					Default:     0,
					Description: "Number of servers to create with zero-padded numeric suffixes. Increasing count preserves existing names and padding; decreasing count is rejected. Cannot be combined with start_index/end_index simultaneously.",
				},
				"start_index": {
					Type:        schema.TypeInt,
					Optional:    true,
					Default:     0,
					Description: "Starting numeric index for server nicknames (>=1). Must be combined with end_index or count.",
				},
				"end_index": {
					Type:        schema.TypeInt,
					Optional:    true,
					Default:     0,
					Description: "Ending numeric index for server nicknames. Must be combined with start_index.",
				},
				"hbas": {
					Type:        schema.TypeList,
					Optional:    true,
					Description: "Legacy state only. Nested HBAs cannot be configured on new servers or changed on existing servers. Use hitachi_vsp_one_server_hba for new relationships.",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"hba_wwn": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: "WWN of the FC HBA (e.g. 50060e8010203040). Mutually exclusive with iscsi_name.",
							},
							"iscsi_name": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: "iSCSI initiator name (e.g. iqn.1991-05.com.example:host01). Mutually exclusive with hba_wwn.",
							},
						},
					},
				},
				"paths": {
					Type:        schema.TypeList,
					Optional:    true,
					Description: "Legacy state only. Nested paths cannot be configured on new servers or changed on existing servers. Use hitachi_vsp_one_server_path for new relationships.",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"hba_wwn": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: "WWN of the FC HBA for this path. Mutually exclusive with iscsi_name.",
							},
							"iscsi_name": {
								Type:        schema.TypeString,
								Optional:    true,
								Description: "iSCSI initiator name for this path. Mutually exclusive with hba_wwn.",
							},
							"port_ids": {
								Type:        schema.TypeList,
								Required:    true,
								Elem:        &schema.Schema{Type: schema.TypeString},
								Description: "Storage port IDs to connect (e.g. [\"CL1-A\", \"CL2-B\"]).",
							},
						},
					},
				},
			},
		},
	},
	"server_count": {
		Type:        schema.TypeInt,
		Computed:    true,
		Description: "Number of servers created (computed automatically).",
	},
	"created_servers": {
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Details of all created servers.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"server_id": {
					Type:        schema.TypeInt,
					Computed:    true,
					Description: "Server ID assigned by the storage system.",
				},
				"nickname": {
					Type:        schema.TypeString,
					Computed:    true,
					Description: "Server nickname.",
				},
			},
		},
	},
	"data": {
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Detailed information about all created servers.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"servers": {
					Type:        schema.TypeList,
					Computed:    true,
					Description: "List of server information.",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"server_id": {
								Type:        schema.TypeInt,
								Computed:    true,
								Description: "Server ID.",
							},
							"nickname": {
								Type:        schema.TypeString,
								Computed:    true,
								Description: "Server nickname.",
							},
							"protocol": {
								Type:        schema.TypeString,
								Computed:    true,
								Description: "Protocol (FC or iSCSI).",
							},
							"os_type": {
								Type:        schema.TypeString,
								Computed:    true,
								Description: "OS type.",
							},
							"os_type_options": {
								Type:        schema.TypeList,
								Computed:    true,
								Elem:        &schema.Schema{Type: schema.TypeInt},
								Description: "OS type options.",
							},
							"total_capacity_in_mib": {
								Type:        schema.TypeInt,
								Computed:    true,
								Description: "Total capacity in MiB.",
							},
							"used_capacity_in_mib": {
								Type:        schema.TypeInt,
								Computed:    true,
								Description: "Used capacity in MiB.",
							},
							"number_of_volumes": {
								Type:        schema.TypeInt,
								Computed:    true,
								Description: "Number of assigned volumes.",
							},
							"number_of_paths": {
								Type:        schema.TypeInt,
								Computed:    true,
								Description: "Number of paths.",
							},
							"paths": {
								Type:        schema.TypeList,
								Computed:    true,
								Description: "Path information.",
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{
										"hba_wwn": {
											Type:        schema.TypeString,
											Computed:    true,
											Description: "HBA WWN.",
										},
										"iscsi_name": {
											Type:        schema.TypeString,
											Computed:    true,
											Description: "iSCSI name.",
										},
										"port_ids": {
											Type:        schema.TypeList,
											Computed:    true,
											Elem:        &schema.Schema{Type: schema.TypeString},
											Description: "Port IDs.",
										},
									},
								},
							},
							"is_inconsistent": {
								Type:        schema.TypeBool,
								Computed:    true,
								Description: "Inconsistency flag.",
							},
							"is_reserved": {
								Type:        schema.TypeBool,
								Computed:    true,
								Description: "Reserved flag.",
							},
							"has_non_fullmesh_lu_paths": {
								Type:        schema.TypeBool,
								Computed:    true,
								Description: "Non-fullmesh LU paths flag.",
							},
							"has_unaligned_os_types": {
								Type:        schema.TypeBool,
								Computed:    true,
								Description: "Unaligned OS types flag.",
							},
							"has_unaligned_os_type_options": {
								Type:        schema.TypeBool,
								Computed:    true,
								Description: "Unaligned OS type options flag.",
							},
						},
					},
				},
			},
		},
	},
	"job_response": {
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Bulk creation job response details.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"status": {
					Type:        schema.TypeString,
					Computed:    true,
					Description: "Job status (normal or error).",
				},
				"progress": {
					Type:        schema.TypeString,
					Computed:    true,
					Description: "Job progress (pending or completed).",
				},
				"error_message": {
					Type:        schema.TypeString,
					Computed:    true,
					Description: "Error message if job failed.",
				},
				"error_resource": {
					Type:        schema.TypeString,
					Computed:    true,
					Description: "Resource that caused the error.",
				},
				"affected_resources": {
					Type:        schema.TypeList,
					Computed:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
					Description: "List of affected resources.",
				},
				"multiple_jobs": {
					Type:        schema.TypeBool,
					Computed:    true,
					Description: "Whether multiple jobs were created.",
				},
			},
		},
	},
}
