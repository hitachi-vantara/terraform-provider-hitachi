package terraform

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	commonlog "terraform-provider-hitachi/hitachi/common/log"
	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ------------------- Bulk Server Resource CRUD Operations -------------------

// ResourceAdminServersBulkCreate creates multiple servers in a single bulk operation
func ResourceAdminServersBulkCreate(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)
	if serial < 1 {
		return diag.Errorf("serial must be specified and must be >= 1")
	}

	servers := d.Get("servers").([]interface{})
	if err := ValidateNewBulkServerRelationships(servers); err != nil {
		return diag.FromErr(err)
	}

	// Build bulk create parameters
	bulkParams, err := buildBulkCreateAdminServerParams(d)
	if err != nil {
		return diag.FromErr(err)
	}

	if len(bulkParams) == 0 {
		return diag.Errorf("no servers specified in bulk creation request")
	}
	if err := validateBulkServerCreateNames(bulkParams); err != nil {
		return diag.FromErr(err)
	}

	log.WriteInfo("Starting bulk creation of %d servers", len(bulkParams))

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}
	return createBulkServers(d, bulkParams, recObj)
}

type bulkServerCreator interface {
	ReconcileReadAdminServer(int) (*gwymodel.AdminServerInfo, error)
	ReconcileCreateAdminServers(gwymodel.CreateAdminServersParams, []gwymodel.AddHostGroupsToServerParam) ([]int, *gwymodel.JobResponse, error)
	ReconcileReadAdminServerHBAs(int) (*gwymodel.ServerHBAList, error)
}

func createBulkServers(d *schema.ResourceData, bulkParams gwymodel.CreateAdminServersParams, recObj bulkServerCreator) diag.Diagnostics {
	log := commonlog.GetLogger()
	serial := d.Get("serial").(int)
	// Perform bulk creation (no host groups in bulk for now, can be added later)
	emptyAddHgParams := []gwymodel.AddHostGroupsToServerParam{}
	serverIDs, jobResponse, createErr := recObj.ReconcileCreateAdminServers(bulkParams, emptyAddHgParams)

	// Store created servers regardless of partial/complete failure
	if len(serverIDs) > 0 {
		log.WriteInfo("Successfully created %d servers", len(serverIDs))
		d.SetId(fmt.Sprintf("%d-%s", serial, formatServerIDs(serverIDs)))

		// Store created server IDs. Nicknames are populated from the server
		// read below; we avoid positional mapping bulkParams[i] because the
		// job response may return IDs in a different order than the input
		// params (especially when multiple batches are used).
		createdServers := make([]map[string]interface{}, len(serverIDs))
		for i, serverID := range serverIDs {
			createdServers[i] = map[string]interface{}{
				"server_id": serverID,
				"nickname":  "",
			}
		}

		if err := d.Set("created_servers", createdServers); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set("server_count", len(serverIDs)); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set("job_response", flattenBulkJobResponse(jobResponse)); err != nil {
			return diag.FromErr(err)
		}

		if createErr != nil {
			return diag.Errorf("bulk server creation was incomplete: %v; returned server IDs %v are recorded in state; inspect storage and the Terraform plan before retrying or replacing", createErr, serverIDs)
		}
		log.WriteInfo("Bulk server creation completed successfully for %d servers", len(serverIDs))
		return refreshBulkServers(d, serverIDs, recObj)
	}

	// A failed request may have created servers without returning their IDs.
	if createErr != nil {
		log.WriteError("Bulk server creation failed: %v", createErr)
		return diag.Errorf("bulk server creation failed without returning server IDs: %v; servers may have been created on storage; inspect the requested nicknames and recover any created servers before retrying", createErr)
	}

	return diag.Errorf("bulk server creation returned no server IDs; servers may have been created on storage; inspect the requested nicknames before retrying")
}

// ResourceAdminServersBulkRead reads the created servers
func ResourceAdminServersBulkRead(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	// Extract server IDs from resource ID
	serverIDs, err := extractServerIDsFromResourceID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	return refreshBulkServers(d, serverIDs, recObj)
}

func refreshBulkServers(d *schema.ResourceData, serverIDs []int, recObj interface {
	ReconcileReadAdminServer(int) (*gwymodel.AdminServerInfo, error)
	ReconcileReadAdminServerHBAs(int) (*gwymodel.ServerHBAList, error)
}) diag.Diagnostics {
	log := commonlog.GetLogger()
	// Read all created servers
	serversInfo := make([]map[string]interface{}, len(serverIDs))
	createdServers := make([]map[string]interface{}, len(serverIDs))
	importing := len(d.Get("servers").([]interface{})) == 0
	var importedServers []map[string]interface{}
	for i, serverID := range serverIDs {
		serverInfo, err := recObj.ReconcileReadAdminServer(serverID)
		if err != nil {
			return diag.Errorf("failed to read server %d: %v", serverID, err)
		}
		if serverInfo == nil {
			return diag.Errorf("failed to read server %d: storage returned no response", serverID)
		}
		createdServers[i] = map[string]interface{}{
			"server_id": serverInfo.ID,
			"nickname":  serverInfo.Nickname,
		}
		if importing {
			hbas, err := recObj.ReconcileReadAdminServerHBAs(serverID)
			if err != nil {
				return diag.Errorf("failed to read HBAs for server %d: %v", serverID, err)
			}
			if hbas == nil {
				return diag.Errorf("no HBA response returned for server %d", serverID)
			}
			importedServers = append(importedServers, flattenImportedBulkServer(serverInfo, hbas))
		}

		serversInfo[i] = map[string]interface{}{
			"server_id":                     serverInfo.ID,
			"nickname":                      serverInfo.Nickname,
			"protocol":                      serverInfo.Protocol,
			"os_type":                       serverInfo.OsType,
			"os_type_options":               serverInfo.OsTypeOptions,
			"total_capacity_in_mib":         serverInfo.TotalCapacity,
			"used_capacity_in_mib":          serverInfo.UsedCapacity,
			"number_of_volumes":             serverInfo.NumberOfVolumes,
			"number_of_paths":               serverInfo.NumberOfPaths,
			"paths":                         flattenAdminServerPaths(serverInfo.Paths),
			"is_inconsistent":               serverInfo.IsInconsistent,
			"is_reserved":                   serverInfo.IsReserved,
			"has_non_fullmesh_lu_paths":     serverInfo.HasNonFullmeshLuPaths,
			"has_unaligned_os_types":        serverInfo.HasUnalignedOsTypes,
			"has_unaligned_os_type_options": serverInfo.HasUnalignedOsTypeOptions,
		}
	}

	if importing {
		if err := d.Set("servers", importedServers); err != nil {
			return diag.FromErr(err)
		}
	}
	if err := d.Set("created_servers", createdServers); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("data", []map[string]interface{}{
		{
			"servers": serversInfo,
		},
	}); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("server_count", len(serverIDs)); err != nil {
		return diag.FromErr(err)
	}

	log.WriteInfo("Bulk server read completed for %d servers", len(serverIDs))
	return nil
}

func flattenImportedBulkServer(server *gwymodel.AdminServerInfo, hbas *gwymodel.ServerHBAList) map[string]interface{} {
	serverHBAs := make([]map[string]interface{}, 0, len(hbas.Data))
	for _, hba := range hbas.Data {
		serverHBAs = append(serverHBAs, map[string]interface{}{
			"hba_wwn":    hba.HbaWwn,
			"iscsi_name": hba.IscsiName,
		})
	}
	return map[string]interface{}{
		"server_nickname": server.Nickname,
		"protocol":        server.Protocol,
		"os_type":         server.OsType,
		"os_type_options": server.OsTypeOptions,
		"is_reserved":     server.IsReserved,
		"hbas":            serverHBAs,
		"paths":           flattenAdminServerPaths(server.Paths),
	}
}

// ResourceAdminServersBulkDelete deletes all created servers
func ResourceAdminServersBulkDelete(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	// Extract server IDs from resource ID
	serverIDs, err := extractServerIDsFromResourceID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	deleteParams := gwymodel.DeleteAdminServerParams{
		KeepLunConfig: d.Get("keep_lun_config").(bool),
	}

	// Use bulk delete which handles path cleanup internally
	deleteErrors := recObj.ReconcileDeleteAdminServers(serverIDs, deleteParams)
	if len(deleteErrors) > 0 {
		var errorStrs []string
		for _, err := range deleteErrors {
			errorStrs = append(errorStrs, err.Error())
		}
		return diag.Errorf("Bulk deletion completed with errors: %v", errorStrs)
	}

	d.SetId("")
	log.WriteInfo("Bulk server deletion completed for %d servers", len(serverIDs))
	return nil
}

// ResourceAdminServersBulkUpdate updates bulk server configuration
func ResourceAdminServersBulkUpdate(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	// Extract existing server IDs from resource ID
	existingServerIDs, err := extractServerIDsFromResourceID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		if d.HasChange("servers") {
			oldServers, _ := d.GetChange("servers")
			if setErr := d.Set("servers", oldServers); setErr != nil {
				return diag.Errorf("initializing server manager: %v; restoring previous server configuration: %v", err, setErr)
			}
		}
		return diag.FromErr(err)
	}

	// Check if servers list changed
	if d.HasChange("servers") {
		log.WriteInfo("Servers list changed - handling additions/removals/updates")

		oldServersRaw, newServersRaw := d.GetChange("servers")
		previousServers := oldServersRaw.([]interface{})
		newServers := newServersRaw.([]interface{})
		oldServers, err := MatchBulkBlocks(previousServers, newServers, "server_nickname")
		if err != nil {
			if setErr := d.Set("servers", previousServers); setErr != nil {
				return diag.Errorf("%v; restoring previous server configuration: %v", err, setErr)
			}
			return diag.FromErr(err)
		}

		changed, err := planBulkServerCountIncrease(oldServers, newServers)
		if err != nil {
			if setErr := d.Set("servers", oldServers); setErr != nil {
				return diag.Errorf("%v; restoring previous server configuration in state: %v", err, setErr)
			}
			return diag.FromErr(err)
		}
		if changed {
			if diags := addBulkServersIncrementally(d, serial, existingServerIDs, oldServers, newServers, recObj); diags.HasError() {
				return diags
			}
			return ResourceAdminServersBulkRead(d)
		}

		attributesChanged, relationshipsChanged, err := classifyBulkServerChanges(oldServers, newServers)
		if err != nil {
			if setErr := d.Set("servers", oldServers); setErr != nil {
				return diag.Errorf("%v; restoring previous server configuration: %v", err, setErr)
			}
			return diag.FromErr(err)
		}
		if relationshipsChanged {
			if err := d.Set("servers", previousServers); err != nil {
				return diag.FromErr(fmt.Errorf("preserving prior server configuration: %w", err))
			}
			return diag.Errorf("updating nested HBAs or paths is not supported; existing relationships were not changed")
		}
		if attributesChanged {
			if err := d.Set("servers", oldServers); err != nil {
				return diag.FromErr(fmt.Errorf("preserving prior server configuration: %w", err))
			}
			if err := updateBulkServerAttributes(existingServerIDs, oldServers, newServers, recObj); err != nil {
				return diag.FromErr(err)
			}
			if err := d.Set("servers", newServers); err != nil {
				return diag.FromErr(fmt.Errorf("recording updated server configuration: %w", err))
			}
			return ResourceAdminServersBulkRead(d)
		}

	}

	// No changes to servers list
	log.WriteInfo("No changes to servers list detected")
	return ResourceAdminServersBulkRead(d)
}

func addBulkServersIncrementally(d *schema.ResourceData, serial int, ids []int, oldServers, newServers []interface{}, recObj interface {
	ReconcileReadAdminServer(int) (*gwymodel.AdminServerInfo, error)
	ReconcileCreateAdminServers(gwymodel.CreateAdminServersParams, []gwymodel.AddHostGroupsToServerParam) ([]int, *gwymodel.JobResponse, error)
}) diag.Diagnostics {
	if err := d.Set("servers", oldServers); err != nil {
		return diag.FromErr(fmt.Errorf("preserving prior server configuration: %w", err))
	}
	found := make(map[string]bool, len(ids))
	for _, id := range ids {
		server, readErr := recObj.ReconcileReadAdminServer(id)
		if readErr != nil {
			return diag.Errorf("cannot safely increase count: reading server %d: %v", id, readErr)
		}
		if server == nil || server.Nickname == "" || found[server.Nickname] {
			return diag.Errorf("cannot safely increase count: server %d has a missing, unexpected, or duplicate nickname", id)
		}
		found[server.Nickname] = true
	}
	additions, wanted, err := resolveIncrementalServerNames(oldServers, newServers, found)
	if err != nil {
		return diag.FromErr(err)
	}
	var missing gwymodel.CreateAdminServersParams
	for _, param := range additions {
		if !found[param.ServerNickname] {
			missing = append(missing, param)
		}
	}
	if len(missing) > 0 {
		created, job, createErr := recObj.ReconcileCreateAdminServers(missing, nil)
		seenIDs := make(map[int]bool, len(ids)+len(created))
		for _, id := range ids {
			seenIDs[id] = true
		}
		uniqueCreated := 0
		for _, id := range created {
			if !seenIDs[id] {
				ids = append(ids, id)
				seenIDs[id] = true
				uniqueCreated++
			}
		}
		d.SetId(fmt.Sprintf("%d-%s", serial, formatServerIDs(ids)))
		if err := d.Set("job_response", flattenBulkJobResponse(job)); err != nil {
			return diag.FromErr(fmt.Errorf("recording server creation response: %w", err))
		}
		if createErr != nil || uniqueCreated != len(missing) {
			return diag.Errorf("incremental server creation was incomplete; recorded returned IDs in state, inspect storage before retrying: created %d of %d; error: %v", uniqueCreated, len(missing), createErr)
		}
		for _, id := range created {
			server, readErr := recObj.ReconcileReadAdminServer(id)
			if readErr != nil {
				return diag.Errorf("created server %d was recorded in state but could not be verified: %v", id, readErr)
			}
			if server == nil || !wanted[server.Nickname] || found[server.Nickname] {
				return diag.Errorf("created server %d was recorded in state but its nickname is missing, unexpected, or duplicated", id)
			}
			found[server.Nickname] = true
		}
	}
	if err := d.Set("servers", newServers); err != nil {
		return diag.FromErr(fmt.Errorf("recording expanded server configuration: %w", err))
	}
	return nil
}

func planBulkServerCountIncrease(oldServers, newServers []interface{}) (bool, error) {
	if len(oldServers) != len(newServers) {
		return false, fmt.Errorf("adding or removing server blocks is not supported; existing servers were not deleted")
	}
	changed := false
	for i := range oldServers {
		oldServer := oldServers[i].(map[string]interface{})
		newServer := newServers[i].(map[string]interface{})
		if oldServer["start_index"] != newServer["start_index"] || oldServer["end_index"] != newServer["end_index"] {
			return false, fmt.Errorf("changing start_index or end_index is not supported; existing servers were not deleted")
		}
		oldCount, newCount := oldServer["count"].(int), newServer["count"].(int)
		if newCount < oldCount {
			return false, fmt.Errorf("reducing server count is not supported; existing servers were not deleted")
		}
		changed = changed || newCount != oldCount
	}
	if !changed {
		return false, nil
	}
	for i := range oldServers {
		oldServer := oldServers[i].(map[string]interface{})
		newServer := newServers[i].(map[string]interface{})
		for key, oldValue := range oldServer {
			if key != "count" && !reflect.DeepEqual(oldValue, newServer[key]) {
				return false, fmt.Errorf("change server count separately from other server settings")
			}
		}
	}
	if _, err := buildBulkCreateAdminServerParamsFromServers(newServers); err != nil {
		return false, err
	}
	return true, nil
}

func resolveIncrementalServerNames(oldServers, newServers []interface{}, found map[string]bool) (gwymodel.CreateAdminServersParams, map[string]bool, error) {
	wanted := make(map[string]bool)
	var additions gwymodel.CreateAdminServersParams
	for i, oldRaw := range oldServers {
		old := oldRaw.(map[string]interface{})
		next := newServers[i].(map[string]interface{})
		oldParams, err := buildBulkCreateAdminServerParamsFromServers([]interface{}{old})
		if err != nil {
			return nil, nil, err
		}
		newParams, err := buildBulkCreateAdminServerParamsFromServers([]interface{}{next})
		if err != nil {
			return nil, nil, err
		}
		oldCount := old["count"].(int)
		newCount := next["count"].(int)
		start := old["start_index"].(int)
		end := old["end_index"].(int)
		nickname := old["server_nickname"].(string)
		if oldCount == 0 && start == 0 && end == 0 && newCount != 0 {
			return nil, nil, fmt.Errorf("cannot increase count on an unexpanded server %q without changing its existing nickname", nickname)
		}
		if start == 0 {
			start = 1
		}
		width := 0
		if oldCount > 0 || end > 0 {
			prefix := nickname + "_"
			for name := range found {
				if !strings.HasPrefix(name, prefix) {
					continue
				}
				suffix := strings.TrimPrefix(name, prefix)
				number, parseErr := strconv.Atoi(suffix)
				if parseErr != nil || number != start || suffix != fmt.Sprintf("%0*d", len(suffix), start) {
					continue
				}
				if width != 0 {
					return nil, nil, fmt.Errorf("cannot safely infer padding for server %q: ambiguous existing nicknames", nickname)
				}
				width = len(suffix)
			}
			if width == 0 {
				return nil, nil, fmt.Errorf("cannot safely infer padding for server %q: first expanded server is missing", nickname)
			}
		}
		for j := range newParams {
			name := newParams[j].ServerNickname
			if width > 0 {
				name = fmt.Sprintf("%s_%0*d", nickname, width, start+j)
			}
			if wanted[name] {
				return nil, nil, fmt.Errorf("duplicate expanded server nickname %q", name)
			}
			wanted[name] = true
			if j < len(oldParams) {
				if !found[name] {
					return nil, nil, fmt.Errorf("cannot safely increase count: existing server %q is not in resource state", name)
				}
				continue
			}
			newParams[j].ServerNickname = name
			additions = append(additions, newParams[j])
		}
	}
	for name := range found {
		if !wanted[name] {
			return nil, nil, fmt.Errorf("cannot safely increase count: unexpected server %q in resource state", name)
		}
	}
	return additions, wanted, nil
}

// buildBulkCreateAdminServerParams converts Terraform data to bulk create parameters
func buildBulkCreateAdminServerParams(d *schema.ResourceData) (gwymodel.CreateAdminServersParams, error) {
	return buildBulkCreateAdminServerParamsFromServers(d.Get("servers").([]interface{}))
}

func buildBulkCreateAdminServerParamsFromServers(serversRaw []interface{}) (gwymodel.CreateAdminServersParams, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	var bulkParams gwymodel.CreateAdminServersParams

	if len(serversRaw) == 0 {
		return nil, fmt.Errorf("servers list is empty")
	}

	for _, serverRaw := range serversRaw {
		serverMap := serverRaw.(map[string]interface{})

		// Required field: server_nickname
		nickname, ok := serverMap["server_nickname"].(string)
		if !ok || nickname == "" {
			return nil, fmt.Errorf("server_nickname is required")
		}

		// Optional fields with defaults
		protocol, _ := serverMap["protocol"].(string)
		osType, _ := serverMap["os_type"].(string)
		isReserved, _ := serverMap["is_reserved"].(bool)

		// Build OS type options if provided
		var osTypeOptions []int
		if osTypeOptsRaw, ok := serverMap["os_type_options"].([]interface{}); ok {
			for _, opt := range osTypeOptsRaw {
				if optInt, ok := opt.(int); ok {
					osTypeOptions = append(osTypeOptions, optInt)
				}
			}
		}

		// Resolve count / start_index / end_index into an expanded list of nicknames.
		count, _ := serverMap["count"].(int)
		startIndex, _ := serverMap["start_index"].(int)
		endIndex, _ := serverMap["end_index"].(int)

		var expandedNicknames []string
		if count > 0 || startIndex > 0 || endIndex > 0 {
			// Validate mutual exclusivity of parameters
			if startIndex > 0 && endIndex > 0 && count > 0 {
				return nil, fmt.Errorf("server %q: specify either start_index+end_index, start_index+count, or count alone — not all three", nickname)
			}
			if endIndex > 0 && startIndex == 0 {
				return nil, fmt.Errorf("server %q: end_index requires start_index to be set", nickname)
			}
			if startIndex > 0 && endIndex == 0 && count == 0 {
				return nil, fmt.Errorf("server %q: start_index must be paired with end_index or count", nickname)
			}

			var resolvedStart, resolvedEnd int
			if startIndex > 0 && endIndex > 0 {
				resolvedStart, resolvedEnd = startIndex, endIndex
			} else if startIndex > 0 && count > 0 {
				resolvedStart = startIndex
				resolvedEnd = startIndex + count - 1
			} else {
				// count only
				resolvedStart, resolvedEnd = 1, count
			}
			if resolvedStart < 1 {
				return nil, fmt.Errorf("server %q: start_index must be >= 1", nickname)
			}
			if resolvedEnd < resolvedStart {
				return nil, fmt.Errorf("server %q: end_index (%d) must be >= start_index (%d)", nickname, resolvedEnd, resolvedStart)
			}
			effectiveCount := resolvedEnd - resolvedStart + 1
			if effectiveCount > 1 {
				// HBAs/paths cannot be specified for multi-server expansions
				if hbasRaw, ok := serverMap["hbas"].([]interface{}); ok && len(hbasRaw) > 0 {
					return nil, fmt.Errorf("server %q: hbas cannot be specified when count > 1", nickname)
				}
				if pathsRaw, ok := serverMap["paths"].([]interface{}); ok && len(pathsRaw) > 0 {
					return nil, fmt.Errorf("server %q: paths cannot be specified when count > 1", nickname)
				}
			}
			pad := len(fmt.Sprintf("%d", resolvedEnd))
			for i := resolvedStart; i <= resolvedEnd; i++ {
				expandedNicknames = append(expandedNicknames, fmt.Sprintf("%s_%0*d", nickname, pad, i))
			}
		} else {
			// Single server, exact nickname
			expandedNicknames = []string{nickname}
		}

		for _, expandedName := range expandedNicknames {
			param := gwymodel.CreateAdminServerParams{
				ServerNickname: expandedName,
				Protocol:       protocol,
				OsType:         osType,
				OsTypeOptions:  osTypeOptions,
				IsReserved:     isReserved,
			}
			bulkParams = append(bulkParams, param)
			log.WriteDebug("TFDebug| Added server to bulk params: %s", expandedName)
		}
	}

	log.WriteInfo("Built bulk create parameters for %d servers", len(bulkParams))
	return bulkParams, nil
}

// formatServerIDs converts slice of integers to comma-separated string
func formatServerIDs(ids []int) string {
	formatted := ""
	for i, id := range ids {
		if i > 0 {
			formatted += ","
		}
		formatted += fmt.Sprintf("%d", id)
	}
	return formatted
}

// extractServerIDsFromResourceID parses resource ID in format "serial-id1,id2,id3..."
func extractServerIDsFromResourceID(resourceID string) ([]int, error) {
	log := commonlog.GetLogger()

	if resourceID == "" {
		return nil, fmt.Errorf("resource ID is empty")
	}

	// Find the dash separator (serial is first part, server IDs are after the dash)
	lastDashIdx := -1
	for i := 0; i < len(resourceID); i++ {
		if resourceID[i] == '-' {
			lastDashIdx = i
			break
		}
	}

	if lastDashIdx < 0 {
		return nil, fmt.Errorf("invalid resource ID format: %s", resourceID)
	}

	idString := resourceID[lastDashIdx+1:]

	// Parse comma-separated IDs
	var ids []int
	for _, idStr := range strings.Split(idString, ",") {
		id, err := strconv.Atoi(idStr)
		if err != nil {
			log.WriteDebug("TFError| Failed to parse server ID %s: %v", idStr, err)
			return nil, fmt.Errorf("failed to parse server ID from resource ID: %w", err)
		}
		ids = append(ids, id)
	}

	return ids, nil
}

// flattenBulkJobResponse converts JobResponse to Terraform map
func flattenBulkJobResponse(jobResp *gwymodel.JobResponse) []map[string]interface{} {
	if jobResp == nil {
		return []map[string]interface{}{}
	}

	return []map[string]interface{}{
		{
			"status":             jobResp.Status,
			"progress":           jobResp.Progress,
			"error_message":      jobResp.ErrorMessage,
			"error_resource":     jobResp.ErrorResource,
			"affected_resources": jobResp.AffectedResources,
			"multiple_jobs":      len(jobResp.MultipleJobs) > 1,
		},
	}
}

// buildBulkAddHBAParamsFromServers builds HBA params from a raw servers slice.
func buildBulkAddHBAParamsFromServers(servers []interface{}, serverIDs []int) gwymodel.AddServerHbaBulkParams {
	var params gwymodel.AddServerHbaBulkParams
	for i, serverRaw := range servers {
		if i >= len(serverIDs) {
			break
		}
		serverMap := serverRaw.(map[string]interface{})
		hbasRaw, ok := serverMap["hbas"].([]interface{})
		if !ok || len(hbasRaw) == 0 {
			continue
		}

		var hbas []gwymodel.ServerHBARequest
		for _, hbaRaw := range hbasRaw {
			hbaMap := hbaRaw.(map[string]interface{})
			hba := gwymodel.ServerHBARequest{}
			if v, ok := hbaMap["hba_wwn"].(string); ok && v != "" {
				hba.HbaWwn = v
			}
			if v, ok := hbaMap["iscsi_name"].(string); ok && v != "" {
				hba.IscsiName = v
			}
			if hba.HbaWwn != "" || hba.IscsiName != "" {
				hbas = append(hbas, hba)
			}
		}

		if len(hbas) > 0 {
			params = append(params, gwymodel.AddServerHbaBulkEntry{
				ServerID: serverIDs[i],
				HBAs:     hbas,
			})
		}
	}
	return params
}

// buildBulkAddPathParamsFromServers builds path params from a raw servers slice.
func buildBulkAddPathParamsFromServers(servers []interface{}, serverIDs []int) gwymodel.AddServerPathBulkParams {
	var params gwymodel.AddServerPathBulkParams
	for i, serverRaw := range servers {
		if i >= len(serverIDs) {
			break
		}
		serverMap := serverRaw.(map[string]interface{})
		pathsRaw, ok := serverMap["paths"].([]interface{})
		if !ok || len(pathsRaw) == 0 {
			continue
		}

		for _, pathRaw := range pathsRaw {
			pathMap := pathRaw.(map[string]interface{})

			var portIDs []string
			if portsRaw, ok := pathMap["port_ids"].([]interface{}); ok {
				for _, p := range portsRaw {
					if s, ok := p.(string); ok && s != "" {
						portIDs = append(portIDs, s)
					}
				}
			}
			if len(portIDs) == 0 {
				continue
			}

			entry := gwymodel.AddServerPathBulkEntry{
				ServerID: serverIDs[i],
				PortIds:  portIDs,
			}
			if v, ok := pathMap["hba_wwn"].(string); ok && v != "" {
				entry.HbaWwn = v
			}
			if v, ok := pathMap["iscsi_name"].(string); ok && v != "" {
				entry.IscsiName = v
			}
			params = append(params, entry)
		}
	}
	return params
}

// buildBulkRemovePathParamsFromDiff builds RemoveServerPathBulkParams for paths
// that exist in oldServers but not in newServers (per server index).
// Ports are grouped per (serverID, initiator) so the API receives portIds as an array.
func buildBulkRemovePathParamsFromDiff(oldServers, newServers []interface{}, serverIDs []int) gwymodel.RemoveServerPathBulkParams {
	var params gwymodel.RemoveServerPathBulkParams

	// Build a set of (serverIdx, initiator, portId) that should remain
	type pathKey struct {
		idx       int
		initiator string
		portID    string
	}
	keepSet := map[pathKey]bool{}
	for i, serverRaw := range newServers {
		if i >= len(serverIDs) {
			break
		}
		serverMap := serverRaw.(map[string]interface{})
		pathsRaw, _ := serverMap["paths"].([]interface{})
		for _, pathRaw := range pathsRaw {
			pathMap := pathRaw.(map[string]interface{})
			initiator, _ := pathMap["hba_wwn"].(string)
			if initiator == "" {
				initiator, _ = pathMap["iscsi_name"].(string)
			}
			if portsRaw, ok := pathMap["port_ids"].([]interface{}); ok {
				for _, p := range portsRaw {
					if portID, ok := p.(string); ok && portID != "" {
						keepSet[pathKey{i, initiator, portID}] = true
					}
				}
			}
		}
	}

	// Group ports-to-remove by (serverIdx, initiator)
	type groupKey struct {
		idx       int
		initiator string
		hbaWwn    string
		iscsiName string
	}
	removeMap := map[groupKey][]string{}
	for i, serverRaw := range oldServers {
		if i >= len(serverIDs) {
			break
		}
		serverMap := serverRaw.(map[string]interface{})
		pathsRaw, _ := serverMap["paths"].([]interface{})
		for _, pathRaw := range pathsRaw {
			pathMap := pathRaw.(map[string]interface{})
			hbaWwn, _ := pathMap["hba_wwn"].(string)
			iscsiName, _ := pathMap["iscsi_name"].(string)
			initiator := hbaWwn
			if initiator == "" {
				initiator = iscsiName
			}
			if portsRaw, ok := pathMap["port_ids"].([]interface{}); ok {
				for _, p := range portsRaw {
					portID, ok := p.(string)
					if !ok || portID == "" {
						continue
					}
					if !keepSet[pathKey{i, initiator, portID}] {
						key := groupKey{i, initiator, hbaWwn, iscsiName}
						removeMap[key] = append(removeMap[key], portID)
					}
				}
			}
		}
	}

	for key, portIDs := range removeMap {
		entry := gwymodel.RemoveServerPathBulkEntry{
			ServerID: serverIDs[key.idx],
			PortIds:  portIDs,
		}
		if key.hbaWwn != "" {
			entry.HbaWwn = key.hbaWwn
		}
		if key.iscsiName != "" {
			entry.IscsiName = key.iscsiName
		}
		params = append(params, entry)
	}
	return params
}
