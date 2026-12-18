package admin

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	config "terraform-provider-hitachi/hitachi/common/config"
	commonlog "terraform-provider-hitachi/hitachi/common/log"
	"terraform-provider-hitachi/hitachi/common/utils"
	model "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"
)

func CheckGwyAsyncResponse(resJSONString *string) (*model.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	log.WriteDebug("TFDebug|resJSONString: %s", *resJSONString)

	var asyncStatusArray []model.AsyncCommandStatus
	var asyncStatusSingle model.AsyncCommandStatus
	var gatewayError model.GatewayError
	var jobResponse model.JobResponse

	raw := []byte(*resJSONString)

	// 1. Try AsyncCommandStatus array
	if err := json.Unmarshal(raw, &asyncStatusArray); err == nil && len(asyncStatusArray) > 0 {
		njobs := len(asyncStatusArray)
		if njobs == 1 {
			// single job
			parts := strings.Split(asyncStatusArray[0].StatusResource, "/")
			jobid, err := strconv.Atoi(parts[len(parts)-1])
			if err != nil {
				return nil, fmt.Errorf("failed to parse JobID from StatusResource: %w", err)
			}
			jobResponse = model.JobResponse{
				JobID: jobid,
			}
			return &jobResponse, nil
		} else if njobs > 1 {
			// multiple jobs
			mjobs := []int{}
			for _, v := range asyncStatusArray {
				parts := strings.Split(v.StatusResource, "/")
				jobid, err := strconv.Atoi(parts[len(parts)-1])
				if err != nil {
					return nil, fmt.Errorf("failed to parse JobID from StatusResource: %w", err)
				}
				mjobs = append(mjobs, jobid)
			}
			jobResponse = model.JobResponse{
				MultipleJobs: mjobs,
			}
			return &jobResponse, nil
		} else {
			return nil, fmt.Errorf("found no StatusResource")
		}
	}

	// 2. Try AsyncCommandStatus single
	if err := json.Unmarshal(raw, &asyncStatusSingle); err == nil && asyncStatusSingle.StatusResource != "" {
		parts := strings.Split(asyncStatusSingle.StatusResource, "/")
		jobid, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil {
			return nil, fmt.Errorf("failed to parse JobID from StatusResource: %w", err)
		}

		jobResponse = model.JobResponse{
			JobID: jobid,
		}
		return &jobResponse, nil
	}

	// 3. Try GatewayError
	if err := json.Unmarshal(raw, &gatewayError); err == nil {
		if gatewayError.ErrorSource != "" {
			jobResponse = model.JobResponse{
				Error: gatewayError,
			}
			return &jobResponse, nil
		}
	}

	// 4. Try JobResponse
	if err := json.Unmarshal(raw, &jobResponse); err != nil {
		log.WriteDebug("TFError| failed to unmarshal JSON response: %v", err)
		return nil, fmt.Errorf("failed to unmarshal JSON response: %+v", err)
	}

	return &jobResponse, nil
}

func CheckJobStatus(storageSetting model.StorageDeviceSettings, jobID string) (*model.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	headers, err := GetAuthTokenHeader(storageSetting.MgmtIP, storageSetting.Username, storageSetting.Password)
	if err != nil {
		log.WriteError(err)
		log.WriteDebug("TFError| error in GetAuthTokenHeader call, err: %v", err)
		return nil, err
	}

	url := GetUrl(storageSetting.MgmtIP, "objects/command-status/"+jobID)

	resJSONString, err := utils.HTTPGet(url, &headers)
	if err != nil {
		log.WriteError(err)
		log.WriteDebug("TFError| error in HTTPGet call, err: %v", err)
		return nil, err
	}

	log.WriteDebug("TFDebug|resJSONString: %s", resJSONString)

	var jobResponse model.JobResponse

	err2 := json.Unmarshal([]byte(resJSONString), &jobResponse)
	if err2 != nil {
		log.WriteDebug("TFError| error in Unmarshal call, err: %v", err2)
		return nil, fmt.Errorf("failed to unmarshal json response: %+v", err2)
	}

	return &jobResponse, nil
}

func CheckResponseAndWaitForJob(storageSetting model.StorageDeviceSettings, resJSONString *string) (*model.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	pjobResponse, err := CheckGwyAsyncResponse(resJSONString)
	if err != nil {
		log.WriteDebug("TFError| error in CheckGwyAsyncResponse call, err: %v", err)
		return pjobResponse, err
	}

	if pjobResponse.JobID == 0 && len(pjobResponse.MultipleJobs) == 0 {
		if pjobResponse.Progress == "" && pjobResponse.Status == "" && pjobResponse.ErrorResource == "" && pjobResponse.ErrorMessage == "" {
			log.WriteDebug("No command status found or JobID and no error or no status/progress found in response, treat this as success.")
			return pjobResponse, nil
		} else {
			// job didn't start
			return pjobResponse, fmt.Errorf(pjobResponse.Error.Message)
		}
	}

	// for single job
	if pjobResponse.JobID != 0 && len(pjobResponse.MultipleJobs) == 0 {
		_, job, err := WaitForJobToComplete(storageSetting, pjobResponse)
		if err != nil {
			log.WriteDebug("TFError| error in WaitForJobToComplete call, err: %v", err)
			return job, err
		}

		log.WriteDebug("TFDebug|Final JOB: %+v", job)

		// if state != "normal" {
		// 	return job, CheckJobGatewayErrorResponse(job.Error, err)
		// }
		return job, nil
	}

	// for multiple jobs - use optimized bulk status polling
	if pjobResponse.JobID == 0 && len(pjobResponse.MultipleJobs) > 0 {
		aggregatedJobResponse, err := WaitForMultipleJobsToCompleteBulk(storageSetting, pjobResponse.MultipleJobs)
		if err != nil {
			log.WriteDebug("TFError| error in WaitForMultipleJobsToCompleteBulk call, err: %v", err)
			return aggregatedJobResponse, err
		}

		log.WriteDebug("TFDebug|Final JOB: %+v", aggregatedJobResponse)
		return aggregatedJobResponse, nil
	}

	return pjobResponse, nil
}

func CheckJobGatewayErrorResponse(gwyError model.GatewayError, httpErr error) error {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	errmsg := ""
	if httpErr != nil {
		errmsg = fmt.Sprintf("%s\n", httpErr.Error())
		log.WriteDebug("TFError| error in HTTP response, err: %v", httpErr)
	}

	gwyJSON, err := json.MarshalIndent(gwyError, "", "  ")
	if err != nil {
		gwyJSON = []byte(fmt.Sprintf("%+v", gwyError))
	}
	errmsg = fmt.Sprintf("%s%s", errmsg, string(gwyJSON))
	if errmsg == "" {
		errmsg = "Failed but got no error message in response"
	}
	return fmt.Errorf("%s", errmsg)
}

func CheckHttpErrorResponse(resJSONString string, httpErr error) error {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	errmsg := ""
	if httpErr != nil {
		errmsg = fmt.Sprintf("%s\n", httpErr.Error())
		log.WriteDebug("TFError| error in HTTP response, err: %v", httpErr)
	}
	errmsg = fmt.Sprintf("%s%+v", errmsg, resJSONString)
	if errmsg == "" {
		errmsg = "Failed but got no error message in response"
	}
	return fmt.Errorf("%s", errmsg)
}

// --- common helpers ---

const (
	firstWaitTime = 1
	maxWaitTime   = 120
)

func calculateMaxRetryCount(apiTimeoutSec int) int {
	waitTime := firstWaitTime
	totalWait := 0
	count := 0

	for totalWait < apiTimeoutSec {
		totalWait += waitTime
		count++
		if waitTime < maxWaitTime {
			waitTime *= 2
			if waitTime > maxWaitTime {
				waitTime = maxWaitTime
			}
		}
	}
	return count
}

func getApiTimeoutSec() int {
	apiTimeoutSec := config.DEFAULT_API_TIMEOUT
	if config.ConfigData != nil && config.ConfigData.APITimeout > 0 {
		apiTimeoutSec = config.ConfigData.APITimeout
	}
	return apiTimeoutSec
}

func monitorJob(storageSetting model.StorageDeviceSettings, jobId int, maxRetry int, log commonlog.ILogger) (*model.JobResponse, error) {
	progress := "processing"
	retryCount := 1
	waitTime := firstWaitTime
	var jobResult *model.JobResponse
	var err error

	for progress != "completed" {
		if retryCount > maxRetry {
			return nil, fmt.Errorf("Timeout Error! Job %d was not completed.", jobId)
		}

		log.WriteDebug("JobID=%d | attempt=%d | waitTime=%v", jobId, retryCount, waitTime)
		time.Sleep(time.Duration(waitTime) * time.Second)

		jobResult, err = CheckJobStatus(storageSetting, strconv.Itoa(jobId))
		if err != nil {
			return nil, fmt.Errorf("JobID=%d: %w", jobId, err)
		}

		progress = jobResult.Progress
		if waitTime*2 < maxWaitTime {
			waitTime *= 2
		} else {
			waitTime = maxWaitTime
		}
		retryCount++
	}
	return jobResult, nil
}

func WaitForJobToComplete(storageSetting model.StorageDeviceSettings, jobResponse *model.JobResponse) (string, *model.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	apiTimeoutSec := getApiTimeoutSec()
	maxRetry := calculateMaxRetryCount(apiTimeoutSec)

	log.WriteDebug("APITimeout=%v MAX_RETRY_COUNT=%v jobId=%v", apiTimeoutSec, maxRetry, jobResponse.JobID)

	jobResult, err := monitorJob(storageSetting, jobResponse.JobID, maxRetry, log)
	if err != nil {
		log.WriteError(err)
		return "", nil, err
	}

	if jobResult.Status != "normal" {
		log.WriteDebug("TFDebug|Error! SSB code : %+v", jobResult.ErrorCode)
		return jobResult.Status, jobResult, fmt.Errorf(jobResult.ErrorMessage)
	}

	log.WriteDebug("TFDebug|Async job %v succeeded.", jobResponse.JobID)
	return jobResult.Status, jobResult, nil
}

// WaitForMultipleJobsToCompleteBulk polls multiple job statuses efficiently using bulk GET
// This replaces the parallel goroutine approach with a single bulk query per poll cycle
// Automatically cleans up command status resources on completion
func WaitForMultipleJobsToCompleteBulk(storageSetting model.StorageDeviceSettings, jobIds []int) (*model.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	apiTimeoutSec := getApiTimeoutSec()
	maxRetry := calculateMaxRetryCount(apiTimeoutSec)

	log.WriteDebug("APITimeout=%v MAX_RETRY_COUNT=%v for %d jobs using bulk polling", apiTimeoutSec, maxRetry, len(jobIds))

	jobResult, err := monitorBulkJobs(storageSetting, jobIds, maxRetry, log)
	if err != nil {
		log.WriteError(err)
		return nil, err
	}

	if jobResult.Status != "normal" {
		log.WriteDebug("TFDebug|Error! SSB code : %+v", jobResult.ErrorCode)
		return jobResult, fmt.Errorf(jobResult.ErrorMessage)
	}

	log.WriteDebug("TFDebug|Async bulk jobs %v succeeded.", jobIds)
	return jobResult, nil
}

func WaitForMultipleJobsToComplete(storageSetting model.StorageDeviceSettings, jobIds []int) (*model.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	apiTimeoutSec := getApiTimeoutSec()
	maxRetry := calculateMaxRetryCount(apiTimeoutSec)

	log.WriteDebug("APITimeout=%v MAX_RETRY_COUNT=%v for %d jobs", apiTimeoutSec, maxRetry, len(jobIds))

	type jobResultWrapper struct {
		jobId int
		resp  *model.JobResponse
		err   error
	}

	resultCh := make(chan jobResultWrapper, len(jobIds))
	var wg sync.WaitGroup

	for _, jobId := range jobIds {
		wg.Add(1)
		go func(jId int) {
			defer wg.Done()
			resp, err := monitorJob(storageSetting, jId, maxRetry, log)
			resultCh <- jobResultWrapper{jobId: jId, resp: resp, err: err}
		}(jobId)
	}

	wg.Wait()
	close(resultCh)

	aggregated := &model.JobResponse{
		Status:            "normal",
		MultipleJobs:      jobIds,
		Progress:          "completed",
		AffectedResources: []string{},
		OperationDetails:  []model.OperationDetail{},
	}

	var errorMessages []string
	var errorResources []string
	var pollingErrors []string
	var uniqueSSB1s []string
	var uniqueSSB2s []string
	firstJobId := 0
	firstFailedProgress := ""

	for res := range resultCh {
		if res.resp != nil {
			aggregated.AffectedResources = append(aggregated.AffectedResources, res.resp.AffectedResources...)
			aggregated.OperationDetails = append(aggregated.OperationDetails, res.resp.OperationDetails...)

			if res.resp.Status != "normal" {
				aggregated.Status = "error" // not "failed"

				if firstJobId == 0 {
					firstJobId = res.resp.JobID
					firstFailedProgress = res.resp.Progress
				}

				// Deduplicate error message
				if res.resp.ErrorMessage != "" && !containsString(errorMessages, res.resp.ErrorMessage) {
					errorMessages = append(errorMessages, res.resp.ErrorMessage)
				}

				// Deduplicate error resource
				if res.resp.ErrorResource != "" && !containsString(errorResources, res.resp.ErrorResource) {
					errorResources = append(errorResources, res.resp.ErrorResource)
				}

				// Deduplicate SSB1 and SSB2 codes
				if res.resp.ErrorCode.SSB1 != "" && !containsString(uniqueSSB1s, res.resp.ErrorCode.SSB1) {
					uniqueSSB1s = append(uniqueSSB1s, res.resp.ErrorCode.SSB1)
				}
				if res.resp.ErrorCode.SSB2 != "" && !containsString(uniqueSSB2s, res.resp.ErrorCode.SSB2) {
					uniqueSSB2s = append(uniqueSSB2s, res.resp.ErrorCode.SSB2)
				}
			}
		}

		if res.err != nil {
			aggregated.Status = "error"
			if firstJobId == 0 {
				firstJobId = res.jobId
				firstFailedProgress = "processing"
			}
			pollingErrors = append(pollingErrors, res.err.Error())
		}
	}

	if aggregated.Status == "error" {
		aggregated.JobID = firstJobId
		aggregated.Progress = firstFailedProgress

		// Combine SSBs if any
		if len(uniqueSSB1s) > 0 || len(uniqueSSB2s) > 0 {
			aggregated.ErrorCode = model.ErrorCode{
				SSB1: strings.Join(uniqueSSB1s, ","),
				SSB2: strings.Join(uniqueSSB2s, ","),
			}
		}

		if len(errorMessages) > 0 {
			aggregated.ErrorMessage = strings.Join(errorMessages, "; ")
		}
		if len(errorResources) > 0 {
			aggregated.ErrorResource = strings.Join(errorResources, "; ")
		}

		// return the errorMessage as err (if present)
		if aggregated.ErrorMessage != "" {
			return aggregated, fmt.Errorf(aggregated.ErrorMessage)
		}
	}

	if len(pollingErrors) > 0 {
		return aggregated, fmt.Errorf("Polling errors: %s", strings.Join(pollingErrors, "; "))
	}

	return aggregated, nil
}

func containsString(slice []string, str string) bool {
	for _, s := range slice {
		if s == str {
			return true
		}
	}
	return false
}

// --- Bulk Command Status Functions ---

// GetBulkCommandStatus queries multiple command statuses in a single request
// Uses query parameter: GET /objects/command-status?ids=1,2,3
func GetBulkCommandStatus(storageSetting model.StorageDeviceSettings, jobIds []int) ([]model.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	if len(jobIds) == 0 {
		return nil, fmt.Errorf("no job IDs provided")
	}

	// Convert job IDs to comma-separated string
	ids := make([]string, len(jobIds))
	for i, id := range jobIds {
		ids[i] = strconv.Itoa(id)
	}
	idString := strings.Join(ids, ",")

	headers, err := GetAuthTokenHeader(storageSetting.MgmtIP, storageSetting.Username, storageSetting.Password)
	if err != nil {
		log.WriteError(err)
		return nil, err
	}

	url := GetUrl(storageSetting.MgmtIP, fmt.Sprintf("objects/command-status?ids=%s", idString))
	log.WriteDebug("TFDebug| Querying bulk command status: %s", url)

	resJSONString, err := utils.HTTPGet(url, &headers)
	if err != nil {
		log.WriteError(err)
		return nil, err
	}

	log.WriteDebug("TFDebug|Bulk status response: %s", resJSONString)

	// The API may return {"data": [...]} or a bare [...] array.
	// Try array first; fall back to the {"data": [...]} wrapper.
	var jobResponses []model.JobResponse
	if err = json.Unmarshal([]byte(resJSONString), &jobResponses); err != nil {
		var wrapped struct {
			Data []model.JobResponse `json:"data"`
		}
		if err2 := json.Unmarshal([]byte(resJSONString), &wrapped); err2 != nil {
			log.WriteDebug("TFError| error unmarshaling bulk response: %v", err)
			return nil, fmt.Errorf("failed to unmarshal bulk command status response: %w", err)
		}
		jobResponses = wrapped.Data
	}

	return jobResponses, nil
}

// DeleteCommandStatus deletes command status resources after completion
// Uses query parameter: DELETE /objects/command-status?ids=1,2,3
func DeleteCommandStatus(storageSetting model.StorageDeviceSettings, jobIds []int) error {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	if len(jobIds) == 0 {
		return nil // Nothing to delete
	}

	// Convert job IDs to comma-separated string
	ids := make([]string, len(jobIds))
	for i, id := range jobIds {
		ids[i] = strconv.Itoa(id)
	}
	idString := strings.Join(ids, ",")

	headers, err := GetAuthTokenHeader(storageSetting.MgmtIP, storageSetting.Username, storageSetting.Password)
	if err != nil {
		log.WriteError(err)
		log.WriteDebug("TFError| error in GetAuthTokenHeader call, err: %v", err)
		return err
	}

	url := GetUrl(storageSetting.MgmtIP, fmt.Sprintf("objects/command-status?ids=%s", idString))
	log.WriteDebug("TFDebug| Deleting bulk command status: %s", url)

	_, err = utils.HTTPDelete(url, &headers)
	if err != nil {
		log.WriteDebug("TFWarn| error deleting command status (non-fatal): %v", err)
		// Log warning but don't fail - cleanup is best-effort
		return nil
	}

	log.WriteInfo("TFInfo| Successfully deleted %d command status resources", len(jobIds))
	return nil
}

// monitorBulkJobs polls command statuses efficiently in bulk
// Uses single GET request per poll cycle instead of individual requests
func monitorBulkJobs(storageSetting model.StorageDeviceSettings, jobIds []int, maxRetry int, log commonlog.ILogger) (*model.JobResponse, error) {
	if len(jobIds) == 0 {
		return nil, fmt.Errorf("no job IDs provided")
	}

	retryCount := 1
	waitTime := firstWaitTime
	var allResponses []model.JobResponse
	allCompleted := false

	for !allCompleted {
		if retryCount > maxRetry {
			// Best effort cleanup before timeout
			_ = DeleteCommandStatus(storageSetting, jobIds)
			return nil, fmt.Errorf("Timeout Error! Bulk jobs were not completed within timeout. Job IDs: %v", jobIds)
		}

		log.WriteDebug("Bulk monitor attempt=%d | waitTime=%v | jobIds=%v", retryCount, waitTime, jobIds)
		time.Sleep(time.Duration(waitTime) * time.Second)

		jobResponses, err := GetBulkCommandStatus(storageSetting, jobIds)
		if err != nil {
			return nil, fmt.Errorf("failed to query bulk command status: %w", err)
		}

		allResponses = jobResponses
		allCompleted = true

		// Check if all jobs have completed
		for _, resp := range jobResponses {
			if resp.Progress != "completed" {
				allCompleted = false
				break
			}
		}

		if !allCompleted {
			if waitTime*2 < maxWaitTime {
				waitTime *= 2
			} else {
				waitTime = maxWaitTime
			}
		}
		retryCount++
	}

	// All jobs completed - aggregate results and cleanup
	aggregated := aggregateBulkResults(allResponses, jobIds)

	// Best effort cleanup
	_ = DeleteCommandStatus(storageSetting, jobIds)

	return aggregated, nil
}

// aggregateBulkResults combines multiple job responses into a single aggregated response
func aggregateBulkResults(jobResponses []model.JobResponse, jobIds []int) *model.JobResponse {
	aggregated := &model.JobResponse{
		Status:            "normal",
		MultipleJobs:      jobIds,
		Progress:          "completed",
		AffectedResources: []string{},
		OperationDetails:  []model.OperationDetail{},
	}

	var errorMessages []string
	var errorResources []string
	var uniqueSSB1s []string
	var uniqueSSB2s []string

	for _, resp := range jobResponses {
		aggregated.AffectedResources = append(aggregated.AffectedResources, resp.AffectedResources...)
		aggregated.OperationDetails = append(aggregated.OperationDetails, resp.OperationDetails...)

		if resp.Status != "normal" {
			aggregated.Status = "error"

			if resp.ErrorMessage != "" && !containsString(errorMessages, resp.ErrorMessage) {
				errorMessages = append(errorMessages, resp.ErrorMessage)
			}
			if resp.ErrorResource != "" && !containsString(errorResources, resp.ErrorResource) {
				errorResources = append(errorResources, resp.ErrorResource)
			}
			if resp.ErrorCode.SSB1 != "" && !containsString(uniqueSSB1s, resp.ErrorCode.SSB1) {
				uniqueSSB1s = append(uniqueSSB1s, resp.ErrorCode.SSB1)
			}
			if resp.ErrorCode.SSB2 != "" && !containsString(uniqueSSB2s, resp.ErrorCode.SSB2) {
				uniqueSSB2s = append(uniqueSSB2s, resp.ErrorCode.SSB2)
			}
		}
	}

	if aggregated.Status == "error" {
		if len(jobResponses) > 0 {
			aggregated.JobID = jobResponses[0].JobID
		}

		if len(uniqueSSB1s) > 0 || len(uniqueSSB2s) > 0 {
			aggregated.ErrorCode = model.ErrorCode{
				SSB1: strings.Join(uniqueSSB1s, ","),
				SSB2: strings.Join(uniqueSSB2s, ","),
			}
		}
		if len(errorMessages) > 0 {
			aggregated.ErrorMessage = strings.Join(errorMessages, "; ")
		}
		if len(errorResources) > 0 {
			aggregated.ErrorResource = strings.Join(errorResources, "; ")
		}
	}

	return aggregated
}
