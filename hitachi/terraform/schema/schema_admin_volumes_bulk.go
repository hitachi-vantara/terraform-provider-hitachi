package terraform

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ResourceAdminVolumesBulkSchema defines the schema for hitachi_vsp_one_volumes
var ResourceAdminVolumesBulkSchema = map[string]*schema.Schema{
	"serial": {
		Type:        schema.TypeInt,
		Required:    true,
		ForceNew:    true,
		Description: "Serial number of the storage system.",
	},
	"alua_setting": {
		Type:        schema.TypeString,
		Optional:    true,
		Description: "ALUA mode applied to all volumes via `POST /volumes/actions/edit-alua-settings/invoke`. Valid values: `ENABLED`, `DISABLED`.",
	},
	"capacity_saving": {
		Type:        schema.TypeString,
		Optional:    true,
		Description: "Capacity saving setting applied to all volumes via `POST /volumes/actions/edit-saving-settings/invoke`. Valid values: `COMPRESSION`, `DEDUPLICATION_AND_COMPRESSION`, `DISABLE`.",
	},
	"compression_acceleration": {
		Type:        schema.TypeBool,
		Optional:    true,
		Description: "Compression acceleration setting applied together with `capacity_saving` via `POST /volumes/actions/edit-saving-settings/invoke`.",
	},
	"keep_lun_config": {
		Type:        schema.TypeBool,
		Optional:    true,
		Default:     false,
		Description: "When true, LUN assignments are preserved when volumes are deleted.",
	},
	"volumes": {
		Type:        schema.TypeList,
		Optional:    true,
		Computed:    true,
		MinItems:    1,
		Description: "List of volumes to create and manage. At least one volumes block is required.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"nickname": {
					Type:        schema.TypeString,
					Required:    true,
					Description: "Volume nickname. Changes trigger `POST /volumes/actions/edit-nicknames/invoke`.",
				},
				"capacity": {
					Type:        schema.TypeInt,
					Required:    true,
					Description: "Volume capacity in MiB. Used only on creation — cannot be changed after create.",
				},
				"pool_id": {
					Type:        schema.TypeInt,
					Required:    true,
					Description: "Storage pool ID. Used only on creation.",
				},
				"volume_id": {
					Type:        schema.TypeInt,
					Computed:    true,
					Description: "Volume ID assigned by the storage system (computed).",
				},
			},
		},
	},
	"volume_ids": {
		Type:        schema.TypeList,
		Computed:    true,
		Description: "IDs of all managed volumes (computed).",
		Elem:        &schema.Schema{Type: schema.TypeInt},
	},
	"volume_count": {
		Type:        schema.TypeInt,
		Computed:    true,
		Description: "Number of volumes managed by this resource (computed).",
	},
	"volume_details": {
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Full details for each managed volume, fetched after every create/update/read.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"volume_id":                       {Type: schema.TypeInt, Computed: true},
				"nickname":                        {Type: schema.TypeString, Computed: true},
				"pool_id":                         {Type: schema.TypeInt, Computed: true},
				"pool_name":                       {Type: schema.TypeString, Computed: true},
				"total_capacity_mb":               {Type: schema.TypeInt, Computed: true},
				"used_capacity_mb":                {Type: schema.TypeInt, Computed: true},
				"free_capacity_mb":                {Type: schema.TypeInt, Computed: true},
				"saving_setting":                  {Type: schema.TypeString, Computed: true},
				"capacity_saving_status":          {Type: schema.TypeString, Computed: true},
				"capacity_saving_progress":        {Type: schema.TypeInt, Computed: true},
				"compression_acceleration":        {Type: schema.TypeBool, Computed: true},
				"is_data_reduction_share_enabled": {Type: schema.TypeBool, Computed: true},
				"number_of_connecting_servers":    {Type: schema.TypeInt, Computed: true},
				"number_of_snapshots":             {Type: schema.TypeInt, Computed: true},
			},
		},
	},
}
