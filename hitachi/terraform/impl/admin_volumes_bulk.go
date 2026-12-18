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

// ResourceAdminVolumesBulkCreate creates N volumes then applies shared bulk settings
func ResourceAdminVolumesBulkCreate(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)
	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	volumesRaw := d.Get("volumes").([]interface{})
	if len(volumesRaw) == 0 {
		return diag.Errorf("at least one volume must be specified")
	}

	// Create each volume individually (they may have different capacities/pools)
	var createdIDs []int
	var createErrors []string
	var updatedVolumes []map[string]interface{}
	one := 1
	for i, volRaw := range volumesRaw {
		volMap := volRaw.(map[string]interface{})
		nickname := volMap["nickname"].(string)
		capacity := int64(volMap["capacity"].(int))
		poolID := volMap["pool_id"].(int)

		params := gwymodel.CreateVolumeParams{
			Capacity:      capacity,
			Number:        &one,
			NicknameParam: gwymodel.VolumeNicknameParam{BaseName: nickname},
			PoolID:        poolID,
		}
		ids, err := recObj.ReconcileCreateAdminVolumes(params)
		if err != nil {
			createErrors = append(createErrors, fmt.Sprintf("volume[%d] (%s): %v", i, nickname, err))
			continue
		}
		createdIDs = append(createdIDs, ids...)
		updatedVolumes = appendCreatedVolumeEntries(updatedVolumes, volMap, ids)
		if len(ids) == 0 {
			createErrors = append(createErrors, fmt.Sprintf("volume[%d] (%s): storage returned no volume IDs", i, nickname))
		}
	}

	if len(createdIDs) == 0 {
		return diag.Errorf("all volume creations failed: %s", strings.Join(createErrors, "; "))
	}

	resourceID := fmt.Sprintf("%d-%s", serial, formatVolumeIDs(createdIDs))
	d.SetId(resourceID)
	_ = d.Set("volume_ids", intsToInterface(createdIDs))
	_ = d.Set("volume_count", len(createdIDs))

	if err := d.Set("volumes", updatedVolumes); err != nil {
		return diag.FromErr(fmt.Errorf("setting created volumes in state: %w", err))
	}

	// Apply shared bulk settings
	var diags diag.Diagnostics
	if len(createErrors) > 0 {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Partial volume creation failure",
			Detail:   strings.Join(createErrors, "; "),
		})
	}
	diags = append(diags, applyBulkVolumeSettings(d, recObj, createdIDs)...)

	// Fetch full volume details after all settings applied
	if volInfos, _, err := recObj.ReconcileReadAdminVolumes(createdIDs); err == nil {
		_ = d.Set("volume_details", flattenVolumeDetails(volInfos))
	}

	return diags
}

func appendCreatedVolumeEntries(entries []map[string]interface{}, volume map[string]interface{}, ids []int) []map[string]interface{} {
	for _, id := range ids {
		entries = append(entries, map[string]interface{}{
			"nickname":  volume["nickname"],
			"capacity":  volume["capacity"],
			"pool_id":   volume["pool_id"],
			"volume_id": id,
		})
	}
	return entries
}

// ResourceAdminVolumesBulkRead refreshes state from storage
func ResourceAdminVolumesBulkRead(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)
	ids, err := extractVolumeIDsFromResourceID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	return refreshBulkVolumes(d, serial, ids, recObj.ReconcileReadAdminVolumes)
}

func refreshBulkVolumes(d *schema.ResourceData, serial int, ids []int, readVolumes func([]int) ([]gwymodel.VolumeInfoByID, []int, error)) diag.Diagnostics {
	log := commonlog.GetLogger()
	volInfos, missingIDs, err := readVolumes(ids)
	if err != nil {
		return diag.FromErr(err)
	}
	if len(d.Get("volumes").([]interface{})) == 0 {
		if len(missingIDs) != 0 {
			return diag.Errorf("cannot import volumes: IDs not found: %v", missingIDs)
		}
		volumes, err := flattenImportedBulkVolumes(ids, volInfos)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("volumes", volumes); err != nil {
			return diag.FromErr(fmt.Errorf("setting imported volumes in state: %w", err))
		}
	}

	// Remove missing IDs
	activeIDs := filterOut(ids, missingIDs)
	for key, value := range map[string]interface{}{
		"volume_ids": intsToInterface(activeIDs), "volume_count": len(activeIDs),
		"volume_details": flattenVolumeDetails(volInfos),
	} {
		if err := d.Set(key, value); err != nil {
			return diag.FromErr(fmt.Errorf("setting %s: %w", key, err))
		}
	}

	if len(activeIDs) == 0 {
		d.SetId("")
	} else {
		d.SetId(fmt.Sprintf("%d-%s", serial, formatVolumeIDs(activeIDs)))
	}

	log.WriteInfo("Bulk volumes read: %d active, %d missing", len(activeIDs), len(missingIDs))
	return nil
}

func flattenImportedBulkVolumes(ids []int, infos []gwymodel.VolumeInfoByID) ([]map[string]interface{}, error) {
	byID := make(map[int]gwymodel.VolumeInfoByID, len(infos))
	for _, info := range infos {
		if _, exists := byID[info.ID]; exists {
			return nil, fmt.Errorf("cannot import volumes: duplicate response for volume %d", info.ID)
		}
		byID[info.ID] = info
	}
	volumes := make([]map[string]interface{}, 0, len(ids))
	for _, id := range ids {
		info, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("cannot import volume %d: storage returned no volume details", id)
		}
		if info.TotalCapacity <= 0 || int64(int(info.TotalCapacity)) != info.TotalCapacity {
			return nil, fmt.Errorf("cannot import volume %d: capacity cannot be represented", id)
		}
		nickname := ""
		if info.Nickname != nil {
			nickname = *info.Nickname
		}
		volumes = append(volumes, map[string]interface{}{
			"volume_id": id, "nickname": nickname,
			"capacity": int(info.TotalCapacity), "pool_id": info.PoolID,
		})
	}
	return volumes, nil
}

// ResourceAdminVolumesBulkUpdate applies changed bulk settings
func ResourceAdminVolumesBulkUpdate(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)
	ids, err := extractVolumeIDsFromResourceID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	var diags diag.Diagnostics

	// Bulk rename if nicknames changed
	if d.HasChange("volumes") {
		oldRaw, newRaw := d.GetChange("volumes")
		oldVols := oldRaw.([]interface{})
		newVols := newRaw.([]interface{})

		if err := d.Set("volumes", oldVols); err != nil {
			return diag.FromErr(fmt.Errorf("preserving prior volume configuration: %w", err))
		}
		updated, err := updateBulkVolumeBlocks(oldVols, newVols, ids, recObj.ReconcileBulkEditVolumeNicknames)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("volumes", updated); err != nil {
			return diag.FromErr(fmt.Errorf("recording updated volume configuration: %w", err))
		}
	}

	// Apply shared setting changes
	diags = append(diags, applyBulkVolumeSettings(d, recObj, ids)...)

	// Re-read full volume details after all edits so state reflects current
	// storage values — every bulk edit operation re-fetches and returns complete volume info.
	if volInfos, _, readErr := recObj.ReconcileReadAdminVolumes(ids); readErr == nil {
		_ = d.Set("volume_details", flattenVolumeDetails(volInfos))
	}
	return diags
}

func updateBulkVolumeBlocks(oldVols, newVols []interface{}, ids []int, rename func(gwymodel.BulkEditVolumeNicknamesParams) error) ([]map[string]interface{}, error) {
	aligned, err := MatchBulkVolumeBlocks(oldVols, newVols)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(oldVols) {
		return nil, fmt.Errorf("cannot safely update volumes: resource IDs do not match previous blocks")
	}
	remaining := make(map[int]bool, len(ids))
	for _, id := range ids {
		if remaining[id] {
			return nil, fmt.Errorf("cannot safely update volumes: duplicate volume ID %d", id)
		}
		remaining[id] = true
	}
	for _, raw := range oldVols {
		id := raw.(map[string]interface{})["volume_id"].(int)
		if !remaining[id] {
			return nil, fmt.Errorf("cannot safely update volumes: volume ID %d does not match resource state", id)
		}
		delete(remaining, id)
	}
	updated := make([]map[string]interface{}, 0, len(newVols))
	var params gwymodel.BulkEditVolumeNicknamesParams
	for i, raw := range newVols {
		old := aligned[i].(map[string]interface{})
		next := raw.(map[string]interface{})
		for _, key := range []string{"capacity", "pool_id"} {
			if old[key] != next[key] {
				return nil, fmt.Errorf("cannot update volume %d: changing %s requires replacement", old["volume_id"], key)
			}
		}
		id := old["volume_id"].(int)
		if old["nickname"] != next["nickname"] {
			params = append(params, gwymodel.BulkEditVolumeNicknameEntry{VolumeId: id, Nickname: next["nickname"].(string)})
		}
		updated = append(updated, map[string]interface{}{
			"volume_id": id, "nickname": next["nickname"], "capacity": next["capacity"], "pool_id": next["pool_id"],
		})
	}
	const batchSize = 32
	for start := 0; start < len(params); start += batchSize {
		end := start + batchSize
		if end > len(params) {
			end = len(params)
		}
		if err := rename(params[start:end]); err != nil {
			return nil, fmt.Errorf("bulk rename failed: %w; inspect storage before retrying because some renames may have succeeded", err)
		}
	}
	return updated, nil
}

// ResourceAdminVolumesBulkDelete deletes all volumes via bulk delete API
func ResourceAdminVolumesBulkDelete(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)
	ids, err := extractVolumeIDsFromResourceID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	recObj, err := getReconcilerManagerForAdminServer(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	// Disconnect any server-volume connections before deleting so the delete
	// does not fail due to volumes still being attached to servers.
	// Server IDs are read directly from VolumeInfoByID.LUNs.
	if volInfos, _, readErr := recObj.ReconcileReadAdminVolumes(ids); readErr == nil {
		var disconnectParams gwymodel.BulkDisconnectVolumeServerConnectionsParams
		seen := map[string]bool{}
		for _, vol := range volInfos {
			for _, lun := range vol.LUNs {
				key := fmt.Sprintf("%d-%d", lun.ServerID, vol.ID)
				if !seen[key] {
					seen[key] = true
					disconnectParams = append(disconnectParams, gwymodel.BulkDisconnectEntry{
						ServerId: lun.ServerID,
						VolumeId: vol.ID,
					})
				}
			}
		}
		if len(disconnectParams) > 0 {
			log.WriteInfo("Disconnecting %d server-volume pairs before delete", len(disconnectParams))
			if _, dcErr := recObj.ReconcileBulkDisconnectVolumeServerConnections(disconnectParams); dcErr != nil {
				log.WriteWarn("Pre-delete disconnect completed with error: %v", dcErr)
			}
		}
	}

	params := gwymodel.BulkDeleteVolumesParams{VolumeIds: ids}
	if _, err := recObj.ReconcileBulkDeleteVolumes(params); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")
	log.WriteInfo("Bulk deleted %d volumes", len(ids))
	return nil
}

// applyBulkVolumeSettings applies alua + saving settings for the given volume IDs
func applyBulkVolumeSettings(d *schema.ResourceData, recObj interface {
	ReconcileBulkEditVolumeAluaSettings(gwymodel.BulkEditVolumeAluaParams) error
	ReconcileBulkEditVolumeSavingSettings(gwymodel.BulkEditVolumeSavingParams) (*gwymodel.JobResponse, error)
}, ids []int) diag.Diagnostics {
	log := commonlog.GetLogger()
	var diags diag.Diagnostics

	if aluaRaw, ok := d.GetOk("alua_setting"); ok {
		alua := strings.ToUpper(aluaRaw.(string))
		log.WriteInfo("Bulk setting ALUA=%s for %d volumes", alua, len(ids))
		if err := recObj.ReconcileBulkEditVolumeAluaSettings(gwymodel.BulkEditVolumeAluaParams{
			AluaSetting: alua,
			VolumeIds:   ids,
		}); err != nil {
			diags = append(diags, diag.Diagnostic{Severity: diag.Warning, Summary: "Bulk ALUA update failed", Detail: err.Error()})
		}
	}

	savingRaw, hasSaving := d.GetOk("capacity_saving")
	comprRaw, hasCompr := d.GetOk("compression_acceleration")
	if hasSaving || hasCompr {
		params := gwymodel.BulkEditVolumeSavingParams{VolumeIds: ids}
		if hasSaving {
			s := strings.ToUpper(savingRaw.(string))
			params.SavingSetting = &s
		}
		if hasCompr {
			b := comprRaw.(bool)
			params.CompressionAcceleration = &b
		}
		log.WriteInfo("Bulk setting saving settings for %d volumes", len(ids))
		if _, err := recObj.ReconcileBulkEditVolumeSavingSettings(params); err != nil {
			diags = append(diags, diag.Diagnostic{Severity: diag.Warning, Summary: "Bulk saving settings update failed", Detail: err.Error()})
		}
	}
	return diags
}

// ---- Helpers ----

func formatVolumeIDs(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

func extractVolumeIDsFromResourceID(resourceID string) ([]int, error) {
	if resourceID == "" {
		return nil, fmt.Errorf("resource ID is empty")
	}
	idx := strings.Index(resourceID, "-")
	if idx < 0 {
		return nil, fmt.Errorf("invalid resource ID: %s", resourceID)
	}
	var ids []int
	for _, s := range strings.Split(resourceID[idx+1:], ",") {
		id, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("cannot parse volume ID from %q: %w", s, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func intsToInterface(ids []int) []interface{} {
	out := make([]interface{}, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

func filterOut(all, remove []int) []int {
	skip := map[int]bool{}
	for _, id := range remove {
		skip[id] = true
	}
	var result []int
	for _, id := range all {
		if !skip[id] {
			result = append(result, id)
		}
	}
	return result
}

// flattenVolumeDetails converts []VolumeInfoByID → []map[string]interface{} for Terraform state.
func flattenVolumeDetails(vols []gwymodel.VolumeInfoByID) []interface{} {
	out := make([]interface{}, len(vols))
	for i, v := range vols {
		nickname := ""
		if v.Nickname != nil {
			nickname = *v.Nickname
		}
		poolName := ""
		if v.PoolName != nil {
			poolName = *v.PoolName
		}
		comprAccel := false
		if v.CompressionAcceleration != nil {
			comprAccel = *v.CompressionAcceleration
		}
		isDataRedShare := false
		if v.IsDataReductionShareEnabled != nil {
			isDataRedShare = *v.IsDataReductionShareEnabled
		}
		savingProgress := -1
		if v.CapacitySavingProgress != nil {
			savingProgress = *v.CapacitySavingProgress
		}
		out[i] = map[string]interface{}{
			"volume_id":                       v.ID,
			"nickname":                        nickname,
			"pool_id":                         v.PoolID,
			"pool_name":                       poolName,
			"total_capacity_mb":               int(v.TotalCapacity),
			"used_capacity_mb":                int(v.UsedCapacity),
			"free_capacity_mb":                int(v.FreeCapacity),
			"saving_setting":                  v.SavingSetting,
			"capacity_saving_status":          v.CapacitySavingStatus,
			"capacity_saving_progress":        savingProgress,
			"compression_acceleration":        comprAccel,
			"is_data_reduction_share_enabled": isDataRedShare,
			"number_of_connecting_servers":    v.NumberOfConnectingServers,
			"number_of_snapshots":             v.NumberOfSnapshots,
		}
	}
	return out
}
