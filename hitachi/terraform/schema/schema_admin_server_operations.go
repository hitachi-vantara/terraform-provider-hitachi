package terraform

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ------------------- Server HBAs Resource Schema -------------------
// ResourceAdminServerHbaSchema defines the schema for managing HBAs on one or
// more VSP One servers. The same schema serves both single-server and
// multi-server usage; the number of servers determines whether the single or
// bulk API is used at apply time.
func ResourceAdminServerHbaSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"serial": {
			Type:        schema.TypeInt,
			Required:    true,
			ForceNew:    true,
			Description: "Serial number of storage",
		},
		"servers": {
			Type:        schema.TypeList,
			Required:    true,
			ForceNew:    true,
			Description: "List of servers to add HBAs to",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"server_id": {
						Type:        schema.TypeInt,
						Required:    true,
						ForceNew:    true,
						Description: "Server ID to add HBAs to",
					},
					"hbas": {
						Type:        schema.TypeList,
						Required:    true,
						ForceNew:    true,
						Description: "List of HBAs to add to the server",
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"hba_wwn": {
									Type:        schema.TypeString,
									Optional:    true,
									ForceNew:    true,
									Description: "HBA World Wide Name",
								},
								"iscsi_name": {
									Type:        schema.TypeString,
									Optional:    true,
									ForceNew:    true,
									Description: "iSCSI initiator name",
								},
							},
						},
					},
				},
			},
		},
		// Computed read-back: per-server HBA information queried from the array.
		"servers_hba_info": {
			Type:        schema.TypeList,
			Computed:    true,
			Description: "Per-server HBA information read back from the storage system",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"server_id": {
						Type:        schema.TypeInt,
						Computed:    true,
						Description: "Server ID",
					},
					"server_hba_count": {
						Type:        schema.TypeInt,
						Computed:    true,
						Description: "Total number of HBAs on the server",
					},
					"server_hba_info": {
						Type:        schema.TypeList,
						Computed:    true,
						Description: "List of server HBA information",
						Elem: &schema.Resource{
							Schema: serverHbaInfoSchema(),
						},
					},
				},
			},
		},
	}
}

// ------------------- Server Paths Resource Schema -------------------
// ResourceAdminServerPathSchema defines the schema for managing paths on one or
// more VSP One servers. The same schema serves both single-server and
// multi-server usage; the number of servers determines whether the single or
// bulk API is used at apply time.
func ResourceAdminServerPathSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"serial": {
			Type:        schema.TypeInt,
			Required:    true,
			ForceNew:    true,
			Description: "Serial number of storage",
		},
		"servers": {
			Type:        schema.TypeList,
			Required:    true,
			ForceNew:    true,
			Description: "List of server paths to add",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"server_id": {
						Type:        schema.TypeInt,
						Required:    true,
						ForceNew:    true,
						Description: "Server ID to add the path to",
					},
					"hba_wwn": {
						Type:        schema.TypeString,
						Optional:    true,
						ForceNew:    true,
						Description: "HBA World Wide Name of the path",
					},
					"iscsi_name": {
						Type:        schema.TypeString,
						Optional:    true,
						ForceNew:    true,
						Description: "iSCSI initiator name of the path",
					},
					"port_ids": {
						Type:        schema.TypeList,
						Required:    true,
						ForceNew:    true,
						Description: "List of port IDs to associate with the path",
						Elem: &schema.Schema{
							Type: schema.TypeString,
						},
					},
				},
			},
		},
	}
}
