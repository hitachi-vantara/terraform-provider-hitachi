package terraform

import (
	// "encoding/json"
	// "errors"
	// "context"
	// "fmt"
	// "io/ioutil"
	"strconv"
	// "time"

	commonlog "terraform-provider-hitachi/hitachi/common/log"

	// mc "terraform-provider-hitachi/hitachi/messagecatalog"

	cache "terraform-provider-hitachi/hitachi/common/cache"
	mc "terraform-provider-hitachi/hitachi/terraform/message-catalog"

	commonutils "terraform-provider-hitachi/hitachi/common/utils"

	reconimpladmin "terraform-provider-hitachi/hitachi/storage/admin/reconciler/impl"
	reconcilermodeladmin "terraform-provider-hitachi/hitachi/storage/admin/reconciler/model"
	reconimpl "terraform-provider-hitachi/hitachi/storage/san/reconciler/impl"
	reconcilermodel "terraform-provider-hitachi/hitachi/storage/san/reconciler/model"
	reconimplvssb "terraform-provider-hitachi/hitachi/storage/vosb/reconciler/impl"
	reconcilermodelvssb "terraform-provider-hitachi/hitachi/storage/vosb/reconciler/model"
	terraformmodel "terraform-provider-hitachi/hitachi/terraform/model"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/jinzhu/copier"
)

func RegisterStorageSystem(d *schema.ResourceData) (*terraformmodel.AllStorageTypes, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	ssList := []*terraformmodel.StorageSystem{}
	var err error
	ss_items := d.Get("san_storage_system").([]interface{})
	if len(ss_items) > 0 {
		ssList, err = GetSanStorageSystem(ss_items)
		if err != nil {
			log.WriteDebug("TFError| error in GetSanStorageSystem, err: %v", err)
			return nil, err
		}
	}

	vssbList := []*terraformmodel.StorageVersionInfo{}
	ss_vosb_items := d.Get("hitachi_vosb_provider").([]interface{})
	if len(ss_vosb_items) > 0 {
		vssbList, err = GetVssbStorageSystem(ss_vosb_items)
		if err != nil {
			log.WriteDebug("TFError| error in GetVssbStorageSystem, err: %v", err)
			return nil, err
		}
	}

	ssAdminList := []*terraformmodel.StorageSystemAdmin{}
	ss_admin_items := d.Get("hitachi_vsp_one_provider").([]interface{})
	if len(ss_admin_items) > 0 {
		ssAdminList, err = GetAdminStorageSystem(ss_admin_items)
		if err != nil {
			log.WriteDebug("TFError| error in GetStorageSystemAdmin, err: %v", err)
			return nil, err
		}
	}

	allStorageTypes := terraformmodel.AllStorageTypes{}
	if ssList != nil {
		allStorageTypes.VspStorageSystem = append(allStorageTypes.VspStorageSystem, ssList...)
	}
	if vssbList != nil {
		allStorageTypes.VssbStorageVersionInfo = append(allStorageTypes.VssbStorageVersionInfo, vssbList...)
	}
	if ssAdminList != nil {
		allStorageTypes.AdminStorageSystem = append(allStorageTypes.AdminStorageSystem, ssAdminList...)
	}

	return &allStorageTypes, nil
}

// getStringField safely reads an optional string field from a schema map.
func getStringField(i map[string]interface{}, key string) string {
	if v, ok := i[key]; ok && v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// getBoolField safely reads an optional bool field from a schema map.
func getBoolField(i map[string]interface{}, key string) bool {
	if v, ok := i[key]; ok && v != nil {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// configureHostTLS builds the per-host TLS settings from the schema map,
// emits a security warning when certificate validation is disabled (unless
// suppressed), and registers the dedicated HTTP client for the host. It must
// be called before the first API call is made to the host.
func configureHostTLS(host string, i map[string]interface{}) error {
	log := commonlog.GetLogger()

	tls := commonutils.TLSSettings{
		ValidateCert: getBoolField(i, "validate_cert"),
		CACert:       getStringField(i, "ca_cert"),
		ClientCert:   getStringField(i, "client_cert"),
		ClientKey:    getStringField(i, "client_key"),
	}
	suppress := getBoolField(i, "suppress_validate_cert_warning")

	if !tls.ValidateCert && !suppress {
		log.WriteInfo("WARNING: validate_cert is set to false for storage %s. Disabling SSL certificate validation is insecure and may expose the connection to man-in-the-middle attacks. It is strongly recommended to set validate_cert = true. Starting with the next major release, the default value of validate_cert will change to true.", host)
	}

	return commonutils.RegisterHostTLS(host, tls)
}

func GetSanStorageSystem(ssItems []interface{}) (ssList []*terraformmodel.StorageSystem, err error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	for _, item := range ssItems {
		i := item.(map[string]interface{})

		serial := i["serial"].(int)
		mgmtIP := i["management_ip"].(string)
		usernameEncoded := i["username"].(string)
		passwordEncoded := i["password"].(string)

		storageSetting := reconcilermodel.StorageDeviceSettings{
			Serial:                      serial,
			Username:                    usernameEncoded,
			Password:                    passwordEncoded,
			MgmtIP:                      mgmtIP,
			ValidateCert:                getBoolField(i, "validate_cert"),
			CACert:                      getStringField(i, "ca_cert"),
			ClientCert:                  getStringField(i, "client_cert"),
			ClientKey:                   getStringField(i, "client_key"),
			SuppressValidateCertWarning: getBoolField(i, "suppress_validate_cert_warning"),
		}

		// Configure per-host TLS (SSL certificate) options before the first API call.
		if err := configureHostTLS(mgmtIP, i); err != nil {
			log.WriteDebug("TFError| error configuring host TLS, err: %v", err)
			return nil, err
		}

		reconObj, err := reconimpl.NewEx(storageSetting)
		if err != nil {
			log.WriteDebug("TFError| error in NewEx, err: %v", err)
			return nil, err
		}

		storageSystem, err := reconObj.GetStorageSystemInfo()
		if err != nil {
			return nil, err
		}

		settingAndInfo := reconcilermodel.StorageSettingsAndInfo{
			Settings: storageSetting,
			Info:     storageSystem,
		}

		// save this to a cache
		cache.WriteToSanCache(strconv.Itoa(serial), settingAndInfo)

		terraformStorageSystem := terraformmodel.StorageSystem{}
		err = copier.Copy(&terraformStorageSystem, storageSystem)
		if err != nil {
			log.WriteDebug("TFError| error in Copy from reconciler to terraform structure, err: %v", err)
			return nil, err
		}

		ssList = append(ssList, &terraformStorageSystem)
	}
	return
}

func GetVssbStorageSystem(ssVssbItems []interface{}) (ssList []*terraformmodel.StorageVersionInfo, err error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	for _, item := range ssVssbItems {
		i := item.(map[string]interface{})

		mgmtIP := i["vosb_address"].(string)
		usernameEncoded := i["username"].(string)
		passwordEncoded := i["password"].(string)

		storageSetting := reconcilermodelvssb.StorageDeviceSettings{
			Username:                    usernameEncoded,
			Password:                    passwordEncoded,
			ClusterAddress:              mgmtIP,
			ValidateCert:                getBoolField(i, "validate_cert"),
			CACert:                      getStringField(i, "ca_cert"),
			ClientCert:                  getStringField(i, "client_cert"),
			ClientKey:                   getStringField(i, "client_key"),
			SuppressValidateCertWarning: getBoolField(i, "suppress_validate_cert_warning"),
		}

		// Configure per-host TLS (SSL certificate) options before the first API call.
		if err := configureHostTLS(mgmtIP, i); err != nil {
			log.WriteDebug("TFError| error configuring host TLS, err: %v", err)
			return nil, err
		}

		reconObj, err := reconimplvssb.NewEx(storageSetting)
		if err != nil {
			log.WriteDebug("TFError| error in NewEx, err: %v", err)
			return nil, err
		}

		versionInfo, err := reconObj.GetStorageVersionInfo()
		if err != nil {
			// log.WriteDebug("TFError| error getting storage system, err: %v", err)
			return nil, err
		}

		settingAndInfo := reconcilermodelvssb.StorageSettingsAndInfo{
			Settings: storageSetting,
			Info:     versionInfo,
		}

		// save this to a cache
		cache.WriteToVssbCache(mgmtIP, settingAndInfo)

		terraformVersionInfo := terraformmodel.StorageVersionInfo{}
		err = copier.Copy(&terraformVersionInfo, versionInfo)
		if err != nil {
			log.WriteDebug("TFError| error in Copy from reconciler to terraform structure, err: %v", err)
			return nil, err
		}

		ssList = append(ssList, &terraformVersionInfo)
	}
	return
}

func GetAdminStorageSystem(ssItems []interface{}) (ssList []*terraformmodel.StorageSystemAdmin, err error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	for _, item := range ssItems {
		i := item.(map[string]interface{})

		serial := i["serial"].(int)
		mgmtIP := i["management_ip"].(string)
		usernameEncoded := i["username"].(string)
		passwordEncoded := i["password"].(string)

		storageSetting := reconcilermodeladmin.StorageDeviceSettings{
			Serial:                      serial,
			Username:                    usernameEncoded,
			Password:                    passwordEncoded,
			MgmtIP:                      mgmtIP,
			ValidateCert:                getBoolField(i, "validate_cert"),
			CACert:                      getStringField(i, "ca_cert"),
			ClientCert:                  getStringField(i, "client_cert"),
			ClientKey:                   getStringField(i, "client_key"),
			SuppressValidateCertWarning: getBoolField(i, "suppress_validate_cert_warning"),
		}

		// Configure per-host TLS (SSL certificate) options before the first API call.
		if err := configureHostTLS(mgmtIP, i); err != nil {
			log.WriteDebug("TFError| error configuring host TLS, err: %v", err)
			return nil, err
		}

		reconObj, err := reconimpladmin.NewEx(storageSetting)
		if err != nil {
			log.WriteDebug("TFError| error in NewEx, err: %v", err)
			return nil, err
		}

		storageSystem, err := reconObj.GetStorageAdminInfo(true)
		if err != nil {
			return nil, err
		}

		settingAndInfo := reconcilermodeladmin.StorageSettingsAndInfo{
			Settings: storageSetting,
			Info:     storageSystem,
		}

		// save this to a cache
		cache.WriteToAdminCache(strconv.Itoa(serial), settingAndInfo)

		terraformStorageSystem := terraformmodel.StorageSystemAdmin{}
		err = copier.Copy(&terraformStorageSystem, storageSystem)
		if err != nil {
			log.WriteDebug("TFError| error in Copy from reconciler to terraform structure, err: %v", err)
			return nil, err
		}

		ssList = append(ssList, &terraformStorageSystem)
	}
	return
}

func GetStorageSystem(d *schema.ResourceData) (*terraformmodel.StorageSystem, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	serial := d.Get("serial").(int)

	// Extract include_detail_info parameter
	detailInfoType := ""
	if includeDetailInfo, ok := d.GetOk("include_detail_info"); ok && includeDetailInfo.(bool) {
		// When includeDetailInfo is true, pass both compressionAcceleration and version
		detailInfoType = "compressionAcceleration,version"
		log.WriteDebug("TFDebug| GetStorageSystem: include_detail_info=true, using detailInfoType: %s", detailInfoType)
	} else {
		log.WriteDebug("TFDebug| GetStorageSystem: include_detail_info=false or not set, no detailInfoType")
	}

	storageSetting, err := cache.GetSanSettingsFromCache(strconv.Itoa(serial))
	if err != nil {
		return nil, err
	}

	setting := reconcilermodel.StorageDeviceSettings{
		Serial:   storageSetting.Serial,
		Username: storageSetting.Username,
		Password: storageSetting.Password,
		MgmtIP:   storageSetting.MgmtIP,
	}

	reconObj, err := reconimpl.NewEx(setting)
	if err != nil {
		log.WriteDebug("TFError| error in NewEx, err: %v", err)
		return nil, err
	}

	log.WriteInfo(mc.GetMessage(mc.INFO_GET_STORAGE_SYSTEM_BEGIN), setting.MgmtIP)
	log.WriteDebug("TFDebug| GetStorageSystem: Calling GetStorageSystemInfo with detailInfoType: '%s'", detailInfoType)
	reconStorageSystem, err := reconObj.GetStorageSystemInfo(detailInfoType)
	if err != nil {
		log.WriteDebug("TFError| error getting storage system, err: %v", err)
		log.WriteError(mc.GetMessage(mc.ERR_GET_STORAGE_SYSTEM_FAILED), setting.MgmtIP)
		return nil, err
	}

	// Converting reconciler to terraform
	terraformStorageSystem := terraformmodel.StorageSystem{}
	err = copier.Copy(&terraformStorageSystem, reconStorageSystem)
	if err != nil {
		log.WriteDebug("TFError| error in Copy from reconciler to terraform structure, err: %v", err)
		return nil, err
	}

	return &terraformStorageSystem, nil
}

func GetStorageSystemAdmin(d *schema.ResourceData) (*terraformmodel.StorageSystemAdmin, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	configurable_capacities := d.Get("with_estimated_configurable_capacities").(bool)
	serial := d.Get("serial").(int)

	storageSetting, err := cache.GetAdminSettingsFromCache(strconv.Itoa(serial))
	if err != nil {
		return nil, err
	}

	setting := reconcilermodeladmin.StorageDeviceSettings{
		Serial:   storageSetting.Serial,
		Username: storageSetting.Username,
		Password: storageSetting.Password,
		MgmtIP:   storageSetting.MgmtIP,
	}

	reconObj, err := reconimpladmin.NewEx(setting)
	if err != nil {
		log.WriteDebug("TFError| error in NewEx, err: %v", err)
		return nil, err
	}

	log.WriteInfo(mc.GetMessage(mc.INFO_GET_STORAGE_SYSTEM_ADMIN_BEGIN), setting.MgmtIP)
	reconStorageSystem, err := reconObj.GetStorageAdminInfo(configurable_capacities)
	if err != nil {
		log.WriteDebug("TFError| error getting storage system, err: %v", err)
		log.WriteError(mc.GetMessage(mc.ERR_GET_STORAGE_SYSTEM_ADMIN_FAILED), setting.MgmtIP)
		return nil, err
	}

	// Converting reconciler to terraform
	terraformStorageSystem := terraformmodel.StorageSystemAdmin{}
	err = copier.Copy(&terraformStorageSystem, reconStorageSystem)
	if err != nil {
		log.WriteDebug("TFError| error in Copy from reconciler to terraform structure, err: %v", err)
		return nil, err
	}
	log.WriteInfo(mc.GetMessage(mc.INFO_GET_STORAGE_SYSTEM_ADMIN_END), setting.MgmtIP)

	return &terraformStorageSystem, nil
}
