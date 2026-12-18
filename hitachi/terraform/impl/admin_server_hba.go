package terraform

import (
	"fmt"
	"strconv"
	"time"

	cache "terraform-provider-hitachi/hitachi/common/cache"
	commonlog "terraform-provider-hitachi/hitachi/common/log"
	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"
	provmanager "terraform-provider-hitachi/hitachi/storage/admin/provisioner"
	provimpl "terraform-provider-hitachi/hitachi/storage/admin/provisioner/impl"
	provmodel "terraform-provider-hitachi/hitachi/storage/admin/provisioner/model"
	reconcilerManager "terraform-provider-hitachi/hitachi/storage/admin/reconciler"
	reconcilerImpl "terraform-provider-hitachi/hitachi/storage/admin/reconciler/impl"
	reconcilerModel "terraform-provider-hitachi/hitachi/storage/admin/reconciler/model"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ------------------- Datasources -------------------

func DatasourceAdminServerHbasRead(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	v, ok := d.GetOk("server_id")
	if !ok {
		return diag.Errorf("server_id must be specified")
	}
	serverID := v.(int)

	// call provisioner directly
	provObj, err := getServerHbaProvisionerManager(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	serverHBAs, err := provObj.GetServerHBAs(serverID)
	if err != nil {
		log.WriteDebug("failed to get server HBAs for server %v: %v", serverID, err)
		return diag.FromErr(fmt.Errorf("failed to get server HBAs for server %v: %v", serverID, err))
	}

	log.WriteDebug("server HBAs %+v", serverHBAs)
	if serverHBAs == nil {
		return nil
	}

	if err := d.Set("server_hba_info", convertMultipleServerHbasToSchema(serverHBAs)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set server_hba_info: %w", err))
	}
	if err := d.Set("server_hba_count", serverHBAs.Count); err != nil {
		return diag.FromErr(err)
	}

	// Set the resource ID so Terraform shows computed fields
	d.SetId(strconv.FormatInt(time.Now().Unix(), 10))

	return nil
}

func DatasourceAdminServerHbaRead(d *schema.ResourceData) diag.Diagnostics {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	v, ok := d.GetOk("server_id")
	if !ok {
		return diag.Errorf("server_id must be specified")
	}
	serverID := v.(int)

	v, ok = d.GetOk("initiator_name")
	if !ok {
		return diag.Errorf("initiator_name must be specified")
	}
	hbaWwn := v.(string)

	log.WriteDebug("Fetching server HBA for server ID %v and HBA WWN %v", serverID, hbaWwn)

	// call provisioner directly
	provObj, err := getServerHbaProvisionerManager(serial)
	if err != nil {
		return diag.FromErr(err)
	}

	serverHBA, err := provObj.GetServerHBAByWwn(serverID, hbaWwn)
	if err != nil {
		log.WriteDebug("failed to get server HBA for server %v, HBA WWN %v: %v", serverID, hbaWwn, err)
		return diag.FromErr(fmt.Errorf("failed to get server HBA for server %v, HBA WWN %v: %v", serverID, hbaWwn, err))
	}

	log.WriteInfo("server HBA info admin_server_hba %+v", serverHBA)
	if serverHBA == nil {
		return nil
	}

	if err := d.Set("server_hba_info", []map[string]interface{}{convertOneServerHbaToSchema(serverHBA)}); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set server_hba_info: %w", err))
	}

	// Set the resource ID so Terraform shows computed fields
	serverHbaStr := fmt.Sprintf("%d-%s", serverHBA.ServerID, serverHBA.HbaWwn)
	d.SetId(serverHbaStr)

	return nil
}

// ------------------- Helpers -------------------
func getServerHbaProvisionerManager(serial int) (provmanager.AdminStorageManager, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	storageSetting, err := cache.GetAdminSettingsFromCache(strconv.Itoa(serial))
	if err != nil {
		return nil, err
	}

	setting := provmodel.StorageDeviceSettings{
		Serial:   storageSetting.Serial,
		Username: storageSetting.Username,
		Password: storageSetting.Password,
		MgmtIP:   storageSetting.MgmtIP,
	}

	provObj, err := provimpl.NewEx(setting)
	if err != nil {
		log.WriteError("failed to get provisioner manager: %v", err)
		return nil, fmt.Errorf("failed to get provisioner manager: %w", err)
	}

	return provObj, nil
}

func convertOneServerHbaToSchema(h *gwymodel.ServerHBA) map[string]interface{} {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	log.WriteInfo("Converting server HBA to schema: %+v", h)

	return map[string]interface{}{
		"server_id":  h.ServerID,
		"hba_wwn":    h.HbaWwn,
		"iscsi_name": h.IscsiName,
		"port_ids":   h.PortIds,
	}
}

func convertMultipleServerHbasToSchema(serverHBAs *gwymodel.ServerHBAList) []map[string]interface{} {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	// Defensive check
	if serverHBAs == nil || len(serverHBAs.Data) == 0 {
		return nil
	}

	hbaList := make([]map[string]interface{}, len(serverHBAs.Data))
	for i, h := range serverHBAs.Data {
		m := convertOneServerHbaToSchema(&h)
		hbaList[i] = m
	}

	return hbaList
}

// ------------------- Helpers -------------------

func getReconcilerManagerForAdminServerHba(serial int) (reconcilerManager.AdminStorageManager, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	storageSetting, err := cache.GetAdminSettingsFromCache(strconv.Itoa(serial))
	if err != nil {
		return nil, err
	}

	setting := reconcilerModel.StorageDeviceSettings{
		Serial:   storageSetting.Serial,
		Username: storageSetting.Username,
		Password: storageSetting.Password,
		MgmtIP:   storageSetting.MgmtIP,
	}

	reconcilerObj, err := reconcilerImpl.NewEx(setting)
	if err != nil {
		log.WriteError("failed to get reconciler manager: %v", err)
		return nil, fmt.Errorf("failed to get reconciler manager: %w", err)
	}

	return reconcilerObj, nil
}
