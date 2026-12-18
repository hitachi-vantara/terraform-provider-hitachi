package admin

import (
	commonlog "terraform-provider-hitachi/hitachi/common/log"
	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"
)

// maxServersPerRequest is the maximum number of server entries the API accepts
// in a single bulk-create call.
const maxServersPerRequest = 100

// CreateAdminServers creates multiple servers in bulk, automatically splitting
// large payloads into batches of maxServersPerRequest to stay within the API limit.
func (psm *adminStorageManager) CreateAdminServers(params gwymodel.CreateAdminServersParams) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	total := len(params)
	log.WriteInfo("Creating %d admin servers in bulk on %s (batch size: %d)", total, psm.storageSetting.Serial, maxServersPerRequest)

	gatewayObj, err := psm.getGatewayManager()
	if err != nil {
		log.WriteError("Failed to get gateway manager: %v", err)
		return nil, err
	}

	log.WriteDebug("TFDebug| Bulk create params for %d servers", total)
	for i, p := range params {
		log.WriteDebug("  [%d] ServerNickname: %s, Protocol: %s, OsType: %s, IsReserved: %v",
			i+1, p.ServerNickname, p.Protocol, p.OsType, p.IsReserved)
	}

	return createAdminServersBatches(params, gatewayObj.CreateAdminServers)
}

func createAdminServersBatches(params gwymodel.CreateAdminServersParams, createBatch func(gwymodel.CreateAdminServersParams) (*gwymodel.JobResponse, error)) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	total := len(params)
	batchCount := (total + maxServersPerRequest - 1) / maxServersPerRequest
	log.WriteDebug("TFDebug| Splitting into %d batch(es) of up to %d servers", batchCount, maxServersPerRequest)

	var merged *gwymodel.JobResponse
	for i := 0; i < total; i += maxServersPerRequest {
		end := i + maxServersPerRequest
		if end > total {
			end = total
		}
		batch := params[i:end]
		batchNum := i/maxServersPerRequest + 1
		log.WriteDebug("TFDebug| Sending batch %d/%d: %d server(s)", batchNum, batchCount, len(batch))

		jobResponse, batchErr := createBatch(batch)
		merged = mergeJobResponses(merged, jobResponse)
		if batchErr != nil {
			log.WriteError("Failed in batch %d/%d for %d admin servers: %v",
				batchNum, batchCount, len(batch), batchErr)
			return merged, batchErr
		}
	}

	log.WriteInfo("Successfully initiated bulk creation of %d admin servers", total)
	return merged, nil
}

// mergeJobResponses combines two JobResponse values by appending OperationDetails
// and AffectedResources from src into dst. If dst is nil, src is returned as-is.
func mergeJobResponses(dst, src *gwymodel.JobResponse) *gwymodel.JobResponse {
	if dst == nil {
		return src
	}
	if src == nil {
		return dst
	}
	dst.OperationDetails = append(dst.OperationDetails, src.OperationDetails...)
	dst.AffectedResources = append(dst.AffectedResources, src.AffectedResources...)
	if src.MultipleJobs != nil {
		dst.MultipleJobs = append(dst.MultipleJobs, src.MultipleJobs...)
	}
	return dst
}
