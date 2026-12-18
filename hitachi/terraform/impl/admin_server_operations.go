package terraform

import (
	"fmt"
	"strconv"
	"strings"

	commonlog "terraform-provider-hitachi/hitachi/common/log"
	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ============================================================================
// Server HBAs Resource CRUD (hitachi_vsp_one_server_hba)
// ============================================================================

func buildAddServerHbaBulkParams(d *schema.ResourceData) (gwymodel.AddServerHbaBulkParams, []int, error) {
	serversRaw := d.Get("servers").([]interface{})

	var params gwymodel.AddServerHbaBulkParams
	var serverIDs []int

	for _, serverRaw := range serversRaw {
		serverMap := serverRaw.(map[string]interface{})
		serverID := serverMap["server_id"].(int)

		hbasRaw := serverMap["hbas"].([]interface{})
		var hbas []gwymodel.ServerHBARequest
		for _, hbaRaw := range hbasRaw {
			hbaMap := hbaRaw.(map[string]interface{})

			hba := gwymodel.ServerHBARequest{}
			if hbaWwn, ok := hbaMap["hba_wwn"].(string); ok {
				hba.HbaWwn = hbaWwn
			}
			if iscsiName, ok := hbaMap["iscsi_name"].(string); ok {
				hba.IscsiName = iscsiName
			}
			if hba.HbaWwn == "" && hba.IscsiName == "" {
				return nil, nil, fmt.Errorf("either hba_wwn or iscsi_name must be provided for each HBA on server %d", serverID)
			}
			hbas = append(hbas, hba)
		}

		if len(hbas) == 0 {
			return nil, nil, fmt.Errorf("at least one HBA must be provided for server %d", serverID)
		}

		params = append(params, gwymodel.AddServerHbaBulkEntry{
			ServerID: serverID,
			HBAs:     hbas,
		})
		serverIDs = append(serverIDs, serverID)
	}

	if len(params) == 0 {
		return nil, nil, fmt.Errorf("at least one server must be provided")
	}

	return params, serverIDs, nil
}

func ResourceAdminServerHbaCreate(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	params, serverIDs, err := buildAddServerHbaBulkParams(d)
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServerHba(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := addServerHBAs(recObj, params); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(buildMultiServerResourceID(serial, "hbas", serverIDs))

	log.WriteInfo("VSP One server HBAs added for %d server(s)", len(serverIDs))
	return ResourceAdminServerHbaRead(d)
}

type serverHBAAdder interface {
	ReconcileCreateAdminServerHBAs(int, gwymodel.CreateServerHBAParams) (*gwymodel.ServerHBAList, error)
	ReconcileAddAdminServerHBAsBulk(gwymodel.AddServerHbaBulkParams) (*gwymodel.JobResponse, error)
}

func addServerHBAs(recObj serverHBAAdder, params gwymodel.AddServerHbaBulkParams) error {
	if len(params) == 1 {
		// Single server: use the single-server add-HBA endpoint (one command-status).
		single := gwymodel.CreateServerHBAParams{HBAs: params[0].HBAs}
		if _, err := recObj.ReconcileCreateAdminServerHBAs(params[0].ServerID, single); err != nil {
			return fmt.Errorf("failed to add HBAs: %w", err)
		}
	} else {
		// Multiple servers: use the bulk add-HBAs endpoint.
		if _, err := recObj.ReconcileAddAdminServerHBAsBulk(params); err != nil {
			return fmt.Errorf("failed to add HBAs in bulk: %w", err)
		}
	}

	return nil
}

func ResourceAdminServerHbaRead(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	provObj, err := getServerHbaProvisionerManager(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	serversRaw := d.Get("servers").([]interface{})
	serversInfo, err := readServerHBAInfo(serversRaw, provObj.GetServerHBAs)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("servers_hba_info", serversInfo); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set servers_hba_info: %w", err))
	}

	log.WriteInfo("VSP One server HBAs (bulk) read completed successfully")
	return nil
}

func readServerHBAInfo(serversRaw []interface{}, getHBAs func(int) (*gwymodel.ServerHBAList, error)) ([]map[string]interface{}, error) {
	serversInfo := make([]map[string]interface{}, 0, len(serversRaw))

	for _, serverRaw := range serversRaw {
		serverMap := serverRaw.(map[string]interface{})
		serverID := serverMap["server_id"].(int)

		entry := map[string]interface{}{
			"server_id": serverID,
		}

		serverHBAs, err := getHBAs(serverID)
		if err != nil {
			return nil, fmt.Errorf("failed to read HBAs for server %d: %w", serverID, err)
		}
		if serverHBAs == nil {
			return nil, fmt.Errorf("no HBA response returned for server %d", serverID)
		}
		hbaInfo := convertMultipleServerHbasToSchema(serverHBAs)
		if hbaInfo == nil {
			hbaInfo = []map[string]interface{}{}
		}
		entry["server_hba_info"] = hbaInfo
		entry["server_hba_count"] = serverHBAs.Count

		serversInfo = append(serversInfo, entry)
	}

	return serversInfo, nil
}

func ResourceAdminServerHbaDelete(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	recObj, err := getReconcilerManagerForAdminServerHba(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	// There is no bulk remove-HBAs endpoint, so remove each HBA individually.
	serversRaw := d.Get("servers").([]interface{})
	for _, serverRaw := range serversRaw {
		serverMap := serverRaw.(map[string]interface{})
		serverID := serverMap["server_id"].(int)

		hbasRaw := serverMap["hbas"].([]interface{})
		for _, hbaRaw := range hbasRaw {
			hbaMap := hbaRaw.(map[string]interface{})

			var initiatorName string
			if hbaWwn, ok := hbaMap["hba_wwn"].(string); ok && hbaWwn != "" {
				initiatorName = hbaWwn
			} else if iscsiName, ok := hbaMap["iscsi_name"].(string); ok && iscsiName != "" {
				initiatorName = iscsiName
			} else {
				return diag.Errorf("no valid initiator name found for HBA deletion on server %d", serverID)
			}

			if _, err := recObj.ReconcileDeleteAdminServerHBA(serverID, initiatorName); err != nil {
				return diag.Errorf("failed to delete HBA %s on server %d: %v", initiatorName, serverID, err)
			} else {
				log.WriteInfo("Successfully deleted HBA %s on server %d", initiatorName, serverID)
			}
		}
	}

	d.SetId("")
	log.WriteInfo("VSP One server HBAs (bulk) deleted successfully")
	return nil
}

// ============================================================================
// Server Paths Resource CRUD (hitachi_vsp_one_server_path)
// ============================================================================

func buildAddServerPathBulkParams(d *schema.ResourceData) (gwymodel.AddServerPathBulkParams, []int, error) {
	serversRaw := d.Get("servers").([]interface{})

	var params gwymodel.AddServerPathBulkParams
	var serverIDs []int

	for _, serverRaw := range serversRaw {
		serverMap := serverRaw.(map[string]interface{})
		serverID := serverMap["server_id"].(int)

		hbaWwn, _ := serverMap["hba_wwn"].(string)
		iscsiName, _ := serverMap["iscsi_name"].(string)

		if hbaWwn == "" && iscsiName == "" {
			return nil, nil, fmt.Errorf("either hba_wwn or iscsi_name must be specified for server %d", serverID)
		}
		if hbaWwn != "" && iscsiName != "" {
			return nil, nil, fmt.Errorf("only one of hba_wwn or iscsi_name can be specified for server %d", serverID)
		}

		portIdsRaw := serverMap["port_ids"].([]interface{})
		portIds := make([]string, len(portIdsRaw))
		for i, p := range portIdsRaw {
			portIds[i] = p.(string)
		}
		if len(portIds) == 0 {
			return nil, nil, fmt.Errorf("at least one port_id must be specified for server %d", serverID)
		}

		params = append(params, gwymodel.AddServerPathBulkEntry{
			ServerID:  serverID,
			HbaWwn:    hbaWwn,
			IscsiName: iscsiName,
			PortIds:   portIds,
		})
		serverIDs = append(serverIDs, serverID)
	}

	if len(params) == 0 {
		return nil, nil, fmt.Errorf("at least one server must be provided")
	}

	return params, serverIDs, nil
}

func buildRemoveServerPathBulkParams(d *schema.ResourceData) (gwymodel.RemoveServerPathBulkParams, error) {
	serversRaw := d.Get("servers").([]interface{})

	var params gwymodel.RemoveServerPathBulkParams

	for _, serverRaw := range serversRaw {
		serverMap := serverRaw.(map[string]interface{})
		serverID := serverMap["server_id"].(int)

		hbaWwn, _ := serverMap["hba_wwn"].(string)
		iscsiName, _ := serverMap["iscsi_name"].(string)

		portIdsRaw := serverMap["port_ids"].([]interface{})
		// The bulk remove-paths endpoint takes portIds as an array per entry.
		var portIdStrings []string
		for _, p := range portIdsRaw {
			portIdStrings = append(portIdStrings, p.(string))
		}
		params = append(params, gwymodel.RemoveServerPathBulkEntry{
			ServerID:  serverID,
			HbaWwn:    hbaWwn,
			IscsiName: iscsiName,
			PortIds:   portIdStrings,
		})
	}

	return params, nil
}

func ResourceAdminServerPathCreate(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	params, serverIDs, err := buildAddServerPathBulkParams(d)
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := addServerPaths(recObj, params); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(buildMultiServerResourceID(serial, "paths", serverIDs))

	log.WriteInfo("VSP One server paths added for %d server(s)", len(serverIDs))
	return ResourceAdminServerPathRead(d)
}

type serverPathAdder interface {
	ReconcileSetAdminServerPath(int, gwymodel.SetAdminServerPathParams) error
	ReconcileAddAdminServerPathsBulk(gwymodel.AddServerPathBulkParams) (*gwymodel.JobResponse, error)
}

func addServerPaths(recObj serverPathAdder, params gwymodel.AddServerPathBulkParams) error {
	if len(params) == 1 {
		// Single server: use the single-server add-path endpoint (one command-status).
		single := gwymodel.SetAdminServerPathParams{
			HbaWwn:    params[0].HbaWwn,
			IscsiName: params[0].IscsiName,
			PortIds:   params[0].PortIds,
		}
		if err := recObj.ReconcileSetAdminServerPath(params[0].ServerID, single); err != nil {
			return fmt.Errorf("failed to add path: %w", err)
		}
	} else {
		// Multiple servers: use the bulk add-paths endpoint.
		if _, err := recObj.ReconcileAddAdminServerPathsBulk(params); err != nil {
			return fmt.Errorf("failed to add paths in bulk: %w", err)
		}
	}

	return nil
}

func ResourceAdminServerPathRead(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	serversRaw := d.Get("servers").([]interface{})
	for _, serverRaw := range serversRaw {
		serverMap := serverRaw.(map[string]interface{})
		serverID := serverMap["server_id"].(int)
		hbaWwn, _ := serverMap["hba_wwn"].(string)
		iscsiName, _ := serverMap["iscsi_name"].(string)

		serverInfo, err := recObj.GetAdminServerInfo(serverID)
		if err != nil {
			return diag.Errorf("failed to read server %d for path verification: %v", serverID, err)
		}
		if serverInfo == nil {
			return diag.Errorf("no server information returned for server %d", serverID)
		}

		pathExists := false
		for _, path := range serverInfo.Paths {
			if (hbaWwn != "" && path.HbaWwn == hbaWwn) || (iscsiName != "" && path.IscsiName == iscsiName) {
				pathExists = true
				break
			}
		}
		if !pathExists {
			log.WriteInfo("Path not found on server %d during read (may have been removed externally)", serverID)
		}
	}

	log.WriteInfo("VSP One server paths (bulk) read completed successfully")
	return nil
}

func ResourceAdminServerPathDelete(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	serversRaw := d.Get("servers").([]interface{})

	if len(serversRaw) == 1 {
		// Single server: use the single-server delete-path endpoint per port (one command-status each).
		serverMap := serversRaw[0].(map[string]interface{})
		serverID := serverMap["server_id"].(int)
		hbaWwn, _ := serverMap["hba_wwn"].(string)
		iscsiName, _ := serverMap["iscsi_name"].(string)
		portIdsRaw := serverMap["port_ids"].([]interface{})
		for _, p := range portIdsRaw {
			delParams := gwymodel.DeleteAdminServerPathParams{
				HbaWwn:    hbaWwn,
				IscsiName: iscsiName,
				PortId:    p.(string),
			}
			if err := recObj.ReconcileDeleteAdminServerPath(serverID, delParams); err != nil {
				return diag.FromErr(fmt.Errorf("failed to remove path on server %d: %w", serverID, err))
			}
		}
	} else {
		// Multiple servers: use the bulk remove-paths endpoint.
		params, err := buildRemoveServerPathBulkParams(d)
		if err != nil {
			return diag.FromErr(err)
		}
		if len(params) > 0 {
			if _, err := recObj.ReconcileRemoveAdminServerPathsBulk(params); err != nil {
				return diag.FromErr(fmt.Errorf("failed to remove paths in bulk: %w", err))
			}
		}
	}

	d.SetId("")
	log.WriteInfo("VSP One server paths deleted successfully")
	return nil
}

// ============================================================================
// Helpers
// ============================================================================

func buildMultiServerResourceID(serial int, kind string, serverIDs []int) string {
	ids := make([]string, len(serverIDs))
	for i, id := range serverIDs {
		ids[i] = strconv.Itoa(id)
	}
	return fmt.Sprintf("%d-%s-%s", serial, kind, strings.Join(ids, "_"))
}
