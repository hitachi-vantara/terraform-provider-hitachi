package terraform

import (
	"context"
	"fmt"

	impl "terraform-provider-hitachi/hitachi/terraform/impl"
	schemaimpl "terraform-provider-hitachi/hitachi/terraform/schema"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ResourceAdminVolumesBulk returns the schema and CRUD handlers for hitachi_vsp_one_volumes
func ResourceAdminVolumesBulk() *schema.Resource {
	return &schema.Resource{
		Description:   "Manage multiple VSP One volumes with shared ALUA and capacity-saving settings in a single resource. Uses bulk APIs internally.",
		CreateContext: resourceAdminVolumesBulkCreate,
		ReadContext:   resourceAdminVolumesBulkRead,
		UpdateContext: resourceAdminVolumesBulkUpdate,
		DeleteContext: resourceAdminVolumesBulkDelete,
		CustomizeDiff: resourceAdminVolumesBulkCustomizeDiff,
		Importer: &schema.ResourceImporter{
			StateContext: importAdminVolumesBulk,
		},
		Schema: schemaimpl.ResourceAdminVolumesBulkSchema,
	}
}

func resourceAdminVolumesBulkCustomizeDiff(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	config := d.GetRawConfig()
	if !config.IsNull() && config.IsKnown() {
		volumes := config.GetAttr("volumes")
		if volumes.IsKnown() && (volumes.IsNull() || volumes.LengthInt() == 0) {
			return fmt.Errorf("at least one volumes block is required")
		}
	}
	if d.Id() == "" || d.HasChange("serial") || !d.HasChange("volumes") {
		return nil
	}
	if !d.NewValueKnown("volumes.#") {
		return fmt.Errorf("cannot safely update volumes: the number of volume blocks must be known during planning")
	}
	oldRaw, newRaw := d.GetChange("volumes")
	oldVolumes, newVolumes := oldRaw.([]interface{}), newRaw.([]interface{})
	if len(oldVolumes) != len(newVolumes) {
		return fmt.Errorf("adding or removing volume blocks is not supported; existing volumes will not be deleted")
	}
	for i := range newVolumes {
		if !d.NewValueKnown(fmt.Sprintf("volumes.%d.nickname", i)) {
			return fmt.Errorf("cannot safely update volumes: nickname at block %d must be known during planning", i)
		}
	}
	aligned, err := impl.MatchBulkVolumeBlocks(oldVolumes, newVolumes)
	if err != nil {
		return err
	}
	for i := range aligned {
		for _, key := range []string{"capacity", "pool_id"} {
			if !d.NewValueKnown(fmt.Sprintf("volumes.%d.%s", i, key)) ||
				aligned[i].(map[string]interface{})[key] != newVolumes[i].(map[string]interface{})[key] {
				for j := range newVolumes {
					for _, field := range []string{"nickname", "capacity", "pool_id"} {
						path := fmt.Sprintf("volumes.%d.%s", j, field)
						if d.HasChange(path) {
							return d.ForceNew(path)
						}
					}
				}
				return fmt.Errorf("cannot safely plan replacement for changed volume %s", key)
			}
		}
	}
	planned := make([]map[string]interface{}, len(newVolumes))
	for i := range newVolumes {
		next := newVolumes[i].(map[string]interface{})
		planned[i] = map[string]interface{}{
			"nickname": next["nickname"], "capacity": next["capacity"],
			"pool_id": next["pool_id"], "volume_id": aligned[i].(map[string]interface{})["volume_id"],
		}
	}
	if err := d.SetNew("volumes", planned); err != nil {
		return fmt.Errorf("planning volume IDs: %w", err)
	}
	return nil
}

func importAdminVolumesBulk(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	serial, id, err := parseBulkResourceImportID(d.Id())
	if err != nil {
		return nil, err
	}
	if err := d.Set("serial", serial); err != nil {
		return nil, fmt.Errorf("setting serial for imported volumes: %w", err)
	}
	d.SetId(id)
	return []*schema.ResourceData{d}, nil
}

func resourceAdminVolumesBulkCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminVolumesBulkCreate(d)
}

func resourceAdminVolumesBulkRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminVolumesBulkRead(d)
}

func resourceAdminVolumesBulkUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminVolumesBulkUpdate(d)
}

func resourceAdminVolumesBulkDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminVolumesBulkDelete(d)
}
