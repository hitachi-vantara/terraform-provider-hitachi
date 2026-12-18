package admin

import (
	"encoding/json"
	"fmt"

	commonlog "terraform-provider-hitachi/hitachi/common/log"
	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"
	prov "terraform-provider-hitachi/hitachi/storage/admin/provisioner"
)

// ReconcileCreateAdminServers performs bulk server creation with reconciliation
// Handles:
// 1. Bulk creation of multiple servers
// 2. Extraction of created server IDs from job response
// 3. Host group addition for each created server
// 4. Error aggregation and reporting
func (psm *adminStorageManager) ReconcileCreateAdminServers(
	params gwymodel.CreateAdminServersParams,
	addHgParams []gwymodel.AddHostGroupsToServerParam) ([]int, *gwymodel.JobResponse, error) {

	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	log.WriteInfo("Starting bulk admin server creation reconciliation for %d servers", len(params))

	// Debug log the parameters
	b, _ := json.MarshalIndent(params, "", "  ")
	log.WriteDebug("Bulk Create Params: %v", string(b))

	if len(params) == 0 {
		return nil, nil, fmt.Errorf("no servers specified for bulk creation")
	}

	provObj, err := psm.getProvisionerManager()
	if err != nil {
		log.WriteError("Failed to get provisioner manager: %v", err)
		return nil, nil, err
	}

	// Execute bulk creation via provisioner
	// Note: Even if jobResponse has errors, we still process it to extract successfully created servers
	jobResponse, err := provObj.CreateAdminServers(params)
	if err != nil {
		log.WriteError("Bulk creation API call failed: %v", err)
		// Don't return immediately - still try to extract any created server IDs
	}

	// Extract created server IDs from job response (regardless of any errors)
	var createdServerIDs []int
	if jobResponse != nil && len(jobResponse.OperationDetails) > 0 {
		for _, opDetail := range jobResponse.OperationDetails {
			if opDetail.OperationType == "CREATE" && opDetail.ResourceType == "Server" {
				// Parse resource ID (should be numeric server ID)
				var serverID int
				_, parseErr := fmt.Sscanf(opDetail.ResourceID, "%d", &serverID)
				if parseErr != nil {
					log.WriteWarn("Failed to parse server ID from operation details: %s", opDetail.ResourceID)
					continue
				}
				createdServerIDs = append(createdServerIDs, serverID)
			}
		}
	}

	log.WriteInfo("Extracted %d created server IDs from job response", len(createdServerIDs))

	// Add host groups if any were specified and servers were created
	if len(addHgParams) > 0 && len(createdServerIDs) > 0 {
		for i, serverID := range createdServerIDs {
			// Use corresponding host group params if available, otherwise skip
			if i < len(addHgParams) && len(addHgParams[i].HostGroups) > 0 {
				log.WriteInfo("Adding host groups to newly created server ID %d", serverID)
				hgErr := psm.AddHostGroupsToServer(serverID, addHgParams[i])
				if hgErr != nil {
					log.WriteWarn("Failed to add host groups to server ID %d: %v", serverID, hgErr)
					// Continue with next server even if host group addition fails
					// This is non-critical compared to server creation
				}
			}
		}
	}

	// Return both created servers AND any errors from the job
	// Important: We return created servers even if there were overall errors
	if err != nil && len(createdServerIDs) == 0 {
		// Only fail if no servers were created at all
		log.WriteError("Bulk admin server creation failed with no servers created")
		return nil, jobResponse, fmt.Errorf("bulk server creation failed: %w", err)
	}

	log.WriteInfo("Bulk admin server creation reconciliation completed with %d servers created", len(createdServerIDs))
	// Return created servers and job response - caller can check jobResponse for partial failure details
	return createdServerIDs, jobResponse, err
}

func (psm *adminStorageManager) ReconcileAddAdminServerHBAsBulk(
	params gwymodel.AddServerHbaBulkParams,
) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	provObj, err := psm.getProvisionerManager()
	if err != nil {
		return nil, err
	}

	return provObj.AddAdminServerHBAsBulk(params)
}

func (psm *adminStorageManager) ReconcileAddAdminServerPathsBulk(
	params gwymodel.AddServerPathBulkParams,
) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	provObj, err := psm.getProvisionerManager()
	if err != nil {
		return nil, err
	}

	return provObj.AddAdminServerPathsBulk(params)
}

func (psm *adminStorageManager) ReconcileRemoveAdminServerPathsBulk(
	params gwymodel.RemoveServerPathBulkParams,
) (*gwymodel.JobResponse, error) {
	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	provObj, err := psm.getProvisionerManager()
	if err != nil {
		return nil, err
	}

	return provObj.RemoveAdminServerPathsBulk(params)
}

// ReconcileDeleteAdminServers performs bulk server deletion
func (psm *adminStorageManager) ReconcileDeleteAdminServers(
	serverIDs []int,
	params gwymodel.DeleteAdminServerParams) []error {

	log := commonlog.GetLogger()
	log.WriteEnter()
	defer log.WriteExit()

	log.WriteInfo("Starting bulk admin server deletion reconciliation for %d servers", len(serverIDs))

	var deleteErrors []error
	provObj, err := psm.getProvisionerManager()
	if err != nil {
		log.WriteError("Failed to get provisioner manager: %v", err)
		return []error{err}
	}

	// Delete each server
	for _, serverID := range serverIDs {
		log.WriteInfo("Deleting server ID %d", serverID)

		// Delete all paths first
		err = deleteAllServerPathsForServer(provObj, serverID)
		if err != nil {
			log.WriteWarn("Failed to delete paths for server ID %d: %v", serverID, err)
			// Continue with server deletion even if path deletion fails
		}

		// Delete the server
		err = provObj.DeleteAdminServer(serverID, params)
		if err != nil {
			// Graceful handling for not-found
			if IsNotFoundError(err) {
				log.WriteWarn("Server ID %d not found during deletion (already deleted)", serverID)
				continue
			}
			log.WriteError("Failed to delete server ID %d: %v", serverID, err)
			deleteErrors = append(deleteErrors, fmt.Errorf("failed to delete server %d: %w", serverID, err))
		}
	}

	if len(deleteErrors) > 0 {
		log.WriteWarn("Bulk deletion completed with %d errors", len(deleteErrors))
		return deleteErrors
	}

	log.WriteInfo("Bulk admin server deletion completed successfully for %d servers", len(serverIDs))
	return nil
}

// deleteAllServerPathsForServer is a helper to delete all paths for a server via provisioner
func deleteAllServerPathsForServer(provObj prov.AdminStorageManager, serverID int) error {
	log := commonlog.GetLogger()
	log.WriteDebug("TFDebug| Deleting all paths for server ID %d", serverID)

	// Get server info to find all existing paths
	serverInfo, err := provObj.GetAdminServerInfo(serverID)
	if err != nil {
		log.WriteWarn("Failed to get server info for path deletion: %v", err)
		return err
	}

	if serverInfo == nil || len(serverInfo.Paths) == 0 {
		log.WriteDebug("No paths found for server ID %d", serverID)
		return nil
	}

	// Delete each path
	for _, path := range serverInfo.Paths {
		for _, portID := range path.PortIds {
			params := gwymodel.DeleteAdminServerPathParams{
				PortId: portID,
			}

			if path.HbaWwn != "" {
				params.HbaWwn = path.HbaWwn
			} else if path.IscsiName != "" {
				params.IscsiName = path.IscsiName
			}

			err = provObj.DeleteAdminServerPath(serverID, params)
			if err != nil {
				log.WriteWarn("Failed to delete path for server ID %d, port %s: %v", serverID, portID, err)
				// Continue deleting other paths
			}
		}
	}

	return nil
}
