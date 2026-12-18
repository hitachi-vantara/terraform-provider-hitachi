package sanstorage

// StorageDeviceSettings .
type StorageDeviceSettings struct {
	Serial   int    `json:"serial"`
	Username string `json:"username"`
	Password string `json:"password"`
	MgmtIP   string `json:"mgmtIP"`
	// SSL certificate options
	ValidateCert                bool   `json:"validateCert"`
	CACert                      string `json:"caCert"`
	ClientCert                  string `json:"clientCert"`
	ClientKey                   string `json:"clientKey"`
	SuppressValidateCertWarning bool   `json:"suppressValidateCertWarning"`
}

// StorageSystem .
type StorageSystem struct {
	StorageDeviceID                    string `json:"storageDeviceId"`
	Model                              string `json:"model"`
	SerialNumber                       int    `json:"serialNumber"`
	MgmtIP                             string `json:"mgmtIP"`
	IP                                 string `json:"ip"`
	ControllerIP1                      string `json:"controllerIP1"`
	ControllerIP2                      string `json:"controllerIP2"`
	MicroVersion                       string `json:"MicroVersion"`
	DetailDkcMicroVersion              string `json:"detailDkcMicroVersion,omitempty"`
	IsCompressionAccelerationAvailable bool   `json:"isCompressionAccelerationAvailable,omitempty"`
	IsSecure                           bool   `json:"isSecure,omitempty"`
	TotalCapacityInMB                  uint64 `json:"totalCapacityInMB"`
	FreeCapacityInMB                   uint64 `json:"freeCapacityInMB"`
	UsedCapacityInMB                   uint64 `json:"usedCapacityInMB"`
}

// StorageSettingsAndInfo
type StorageSettingsAndInfo struct {
	Settings StorageDeviceSettings `json:"settings"`
	Info     *StorageSystem        `json:"info"`
}
