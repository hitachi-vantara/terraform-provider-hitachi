package terraform

import (
	"fmt"

	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"
)

// ValidateNewBulkServerRelationships preserves legacy fields in state while
// requiring new relationships to be created through the separate resources.
func ValidateNewBulkServerRelationships(servers []interface{}) error {
	for i, raw := range servers {
		server := raw.(map[string]interface{})
		for _, key := range []string{"hbas", "paths"} {
			if values, ok := server[key].([]interface{}); ok && len(values) > 0 {
				return fmt.Errorf("servers[%d].%s: nested relationships are not supported for new servers; use hitachi_vsp_one_server_hba and hitachi_vsp_one_server_path resources", i, key)
			}
		}
	}
	return nil
}

func validateBulkServerCreateNames(params gwymodel.CreateAdminServersParams) error {
	names := make(map[string]bool, len(params))
	for _, param := range params {
		if names[param.ServerNickname] {
			return fmt.Errorf("duplicate expanded server nickname %q", param.ServerNickname)
		}
		names[param.ServerNickname] = true
	}
	return nil
}
