package terraform

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	impl "terraform-provider-hitachi/hitachi/terraform/impl"
	schemaimpl "terraform-provider-hitachi/hitachi/terraform/schema"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ResourceAdminServersBulk returns the schema and CRUD handlers for bulk server operations
func ResourceAdminServersBulk() *schema.Resource {
	return &schema.Resource{
		Description:   "Manage multiple VSP One servers in bulk with a single API call",
		CreateContext: resourceAdminServersBulkCreate,
		ReadContext:   resourceAdminServersBulkRead,
		UpdateContext: resourceAdminServersBulkUpdate,
		DeleteContext: resourceAdminServersBulkDelete,
		CustomizeDiff: resourceAdminServersBulkCustomizeDiff,
		Importer: &schema.ResourceImporter{
			StateContext: importAdminServersBulk,
		},
		Schema: schemaimpl.ResourceAdminServersBulkSchema,
	}
}

func resourceAdminServersBulkCustomizeDiff(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	if !d.NewValueKnown("servers.#") {
		return nil
	}
	if d.Id() == "" || d.HasChange("serial") {
		return impl.ValidateNewBulkServerRelationships(d.Get("servers").([]interface{}))
	}
	if !d.HasChange("servers") {
		return nil
	}
	oldRaw, newRaw := d.GetChange("servers")
	oldServers, newServers := oldRaw.([]interface{}), newRaw.([]interface{})
	if len(oldServers) != len(newServers) {
		return fmt.Errorf("adding or removing server blocks is not supported; existing servers will not be deleted")
	}
	for i := range newServers {
		if !d.NewValueKnown(fmt.Sprintf("servers.%d.server_nickname", i)) {
			return nil
		}
	}
	aligned, err := impl.MatchBulkBlocks(oldServers, newServers, "server_nickname")
	if err != nil {
		return err
	}
	for i := range aligned {
		for _, key := range []string{"hbas", "paths"} {
			path := fmt.Sprintf("servers.%d.%s", i, key)
			if d.NewValueKnown(path) && !reflect.DeepEqual(aligned[i].(map[string]interface{})[key], newServers[i].(map[string]interface{})[key]) {
				return fmt.Errorf("servers[%d]: updating nested HBAs or paths is not supported; existing relationships will not be changed", i)
			}
		}
		for _, key := range []string{"protocol", "is_reserved", "os_type", "os_type_options"} {
			path := fmt.Sprintf("servers.%d.%s", i, key)
			if !d.NewValueKnown(path) {
				continue
			}
			oldValue := aligned[i].(map[string]interface{})[key]
			newValue := newServers[i].(map[string]interface{})[key]
			if err := impl.ValidateBulkServerAttributeChange(key, oldValue, newValue); err != nil {
				return fmt.Errorf("servers[%d]: %w", i, err)
			}
		}
	}
	return nil
}

func resourceAdminServersBulkCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminServersBulkCreate(d)
}

func resourceAdminServersBulkRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminServersBulkRead(d)
}

func resourceAdminServersBulkUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminServersBulkUpdate(d)
}

func resourceAdminServersBulkDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminServersBulkDelete(d)
}

// importAdminServersBulk handles import of existing servers
// Import ID format: <serial>-<server_id1>,<server_id2>,<server_id3>...
// Example: terraform import hitachi_vsp_one_servers.bulk '12345-10,11,12,13,14'
func importAdminServersBulk(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	serial, id, err := parseBulkResourceImportID(d.Id())
	if err != nil {
		return nil, err
	}
	if err := d.Set("serial", serial); err != nil {
		return nil, fmt.Errorf("setting serial for imported servers: %w", err)
	}
	if err := d.Set("keep_lun_config", false); err != nil {
		return nil, fmt.Errorf("setting default keep_lun_config for imported servers: %w", err)
	}
	if err := d.Set("job_response", []interface{}{}); err != nil {
		return nil, fmt.Errorf("initializing job_response for imported servers: %w", err)
	}
	d.SetId(id)
	return []*schema.ResourceData{d}, nil
}

func parseBulkResourceImportID(rawID string) (int, string, error) {
	importID, err := trimImportID(rawID)
	if err != nil {
		return 0, "", err
	}
	parts := strings.SplitN(importID, "-", 2)
	if len(parts) != 2 {
		return 0, "", fmt.Errorf("invalid import id %q; expected '<serial>-<id[,id...]>'", importID)
	}
	serial, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || serial < 1 {
		return 0, "", fmt.Errorf("invalid serial %q in import id; expected a positive integer", parts[0])
	}
	rawIDs := strings.Split(parts[1], ",")
	ids := make([]string, 0, len(rawIDs))
	seen := make(map[int]bool, len(rawIDs))
	for _, rawID := range rawIDs {
		id, err := strconv.Atoi(strings.TrimSpace(rawID))
		if err != nil || id < 0 {
			return 0, "", fmt.Errorf("invalid ID %q in import id; expected a non-negative integer", rawID)
		}
		if seen[id] {
			return 0, "", fmt.Errorf("duplicate ID %d in import id", id)
		}
		seen[id] = true
		ids = append(ids, strconv.Itoa(id))
	}
	return serial, fmt.Sprintf("%d-%s", serial, strings.Join(ids, ",")), nil
}
