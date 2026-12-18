package admin

import (
	commonlog "terraform-provider-hitachi/hitachi/common/log"
	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"
)

// maxHBAsPerRequest is the maximum number of server entries allowed in a single
// bulk add-HBAs API call.
const maxHBAsPerRequest = 32

// maxPathsPerRequest is the maximum number of path entries allowed in a single
// bulk add-paths or remove-paths API call.
const maxPathsPerRequest = 64

// AddAdminServerHBAsBulk adds HBAs in bulk, automatically batching the payload
// into groups of maxHBAsPerRequest to stay within the API limit.
func (psm *adminStorageManager) AddAdminServerHBAsBulk(params gwymodel.AddServerHbaBulkParams) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	gatewayObj, err := psm.getGatewayManager()
	if err != nil {
		return nil, err
	}

	total := len(params)
	batchCount := (total + maxHBAsPerRequest - 1) / maxHBAsPerRequest
	log.WriteDebug("TFDebug| add-HBA: %d server entries in %d batch(es) of up to %d",
		total, batchCount, maxHBAsPerRequest)

	var merged *gwymodel.JobResponse
	for i := 0; i < total; i += maxHBAsPerRequest {
		end := i + maxHBAsPerRequest
		if end > total {
			end = total
		}
		batch := params[i:end]
		batchNum := i/maxHBAsPerRequest + 1
		log.WriteDebug("TFDebug| add-HBA batch %d/%d: %d server(s)", batchNum, batchCount, len(batch))

		resp, batchErr := gatewayObj.AddAdminServerHBAsBulk(batch)
		if batchErr != nil {
			log.WriteError("Failed in add-HBA batch %d/%d: %v", batchNum, batchCount, batchErr)
			return merged, batchErr
		}
		merged = mergeJobResponses(merged, resp)
	}
	return merged, nil
}

// AddAdminServerPathsBulk adds paths in bulk, automatically batching the payload
// into groups of maxPathsPerRequest to stay within the API limit.
func (psm *adminStorageManager) AddAdminServerPathsBulk(params gwymodel.AddServerPathBulkParams) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	gatewayObj, err := psm.getGatewayManager()
	if err != nil {
		return nil, err
	}

	total := len(params)
	batchCount := (total + maxPathsPerRequest - 1) / maxPathsPerRequest
	log.WriteDebug("TFDebug| add-paths: %d entries in %d batch(es) of up to %d",
		total, batchCount, maxPathsPerRequest)

	var merged *gwymodel.JobResponse
	for i := 0; i < total; i += maxPathsPerRequest {
		end := i + maxPathsPerRequest
		if end > total {
			end = total
		}
		batch := params[i:end]
		batchNum := i/maxPathsPerRequest + 1
		log.WriteDebug("TFDebug| add-paths batch %d/%d: %d entry(ies)", batchNum, batchCount, len(batch))

		resp, batchErr := gatewayObj.AddAdminServerPathsBulk(batch)
		if batchErr != nil {
			log.WriteError("Failed in add-paths batch %d/%d: %v", batchNum, batchCount, batchErr)
			return merged, batchErr
		}
		merged = mergeJobResponses(merged, resp)
	}
	return merged, nil
}

func (psm *adminStorageManager) RemoveAdminServerPathsBulk(params gwymodel.RemoveServerPathBulkParams) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	gatewayObj, err := psm.getGatewayManager()
	if err != nil {
		return nil, err
	}

	return gatewayObj.RemoveAdminServerPathsBulk(params)
}
