package terraform

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	gwymodel "terraform-provider-hitachi/hitachi/storage/admin/gateway/model"
)

type bulkServerAttributeReconciler interface {
	ReconcileReadAdminServer(int) (*gwymodel.AdminServerInfo, error)
	ReconcileUpdateAdminServer(int, gwymodel.UpdateAdminServerParams, gwymodel.AddHostGroupsToServerParam) (int, error)
}

func classifyBulkServerChanges(oldServers, newServers []interface{}) (bool, bool, error) {
	attributesChanged, relationshipsChanged := false, false
	for i := range oldServers {
		old := oldServers[i].(map[string]interface{})
		next := newServers[i].(map[string]interface{})
		for _, key := range []string{"protocol", "is_reserved", "os_type", "os_type_options"} {
			if err := ValidateBulkServerAttributeChange(key, old[key], next[key]); err != nil {
				return false, false, fmt.Errorf("servers[%d]: %w", i, err)
			}
		}
		for _, key := range []string{"server_nickname", "os_type", "os_type_options"} {
			attributesChanged = attributesChanged || !reflect.DeepEqual(old[key], next[key])
		}
		for _, key := range []string{"hbas", "paths"} {
			relationshipsChanged = relationshipsChanged || !reflect.DeepEqual(old[key], next[key])
		}
	}
	return attributesChanged, relationshipsChanged, nil
}

// ValidateBulkServerAttributeChange enforces the capabilities of the existing
// single-server update request, which cannot encode these changes.
func ValidateBulkServerAttributeChange(key string, oldValue, newValue interface{}) error {
	if reflect.DeepEqual(oldValue, newValue) {
		return nil
	}
	switch key {
	case "protocol", "is_reserved":
		return fmt.Errorf("changing %s on an existing server is not supported by this provider", key)
	case "os_type":
		if newValue.(string) == "" {
			return fmt.Errorf("clearing os_type on an existing server is not supported by this provider")
		}
	case "os_type_options":
		if len(newValue.([]interface{})) == 0 && len(oldValue.([]interface{})) > 0 {
			return fmt.Errorf("clearing os_type_options on an existing server is not supported by this provider")
		}
	}
	return nil
}

type bulkServerUpdate struct {
	id       int
	current  *gwymodel.AdminServerInfo
	nickname string
	old      map[string]interface{}
	next     map[string]interface{}
}

// Match by names, never by job response order. Both old and new names are
// accepted so an interrupted multi-server rename can be retried safely.
func planBulkServerAttributeUpdates(ids []int, oldServers, newServers []interface{}, rec bulkServerAttributeReconciler) ([]bulkServerUpdate, error) {
	current := make(map[int]*gwymodel.AdminServerInfo, len(ids))
	seenNames := make(map[string]bool, len(ids))
	for _, id := range ids {
		info, err := rec.ReconcileReadAdminServer(id)
		if err != nil {
			return nil, fmt.Errorf("reading server %d before update: %w", id, err)
		}
		if info == nil || info.Nickname == "" || seenNames[info.Nickname] || current[id] != nil {
			return nil, fmt.Errorf("cannot safely update server %d: missing or duplicate server identity", id)
		}
		current[id] = info
		seenNames[info.Nickname] = true
	}
	used := make(map[int]bool, len(ids))
	targets := make(map[string]bool, len(ids))
	var updates []bulkServerUpdate
	for i, raw := range oldServers {
		old := raw.(map[string]interface{})
		next := newServers[i].(map[string]interface{})
		expanded, err := buildBulkCreateAdminServerParamsFromServers([]interface{}{old})
		if err != nil {
			return nil, err
		}
		oldName, newName := old["server_nickname"].(string), next["server_nickname"].(string)
		if newName == "" {
			return nil, fmt.Errorf("server_nickname must not be empty")
		}
		start := old["start_index"].(int)
		if start == 0 {
			start = 1
		}
		isExpanded := old["count"].(int) > 0 || old["start_index"].(int) > 0 || old["end_index"].(int) > 0
		width := 0
		for offset := range expanded {
			var matchedID int
			var matched *gwymodel.AdminServerInfo
			var suffix string
			for id, info := range current {
				matchedSuffix, ok := bulkServerNameSuffix(info.Nickname, oldName, newName, start+offset, isExpanded)
				if !ok {
					continue
				}
				if matched != nil {
					return nil, fmt.Errorf("cannot safely update %q: multiple servers match index %d", oldName, start+offset)
				}
				matchedID, matched, suffix = id, info, matchedSuffix
			}
			if matched == nil || used[matchedID] {
				return nil, fmt.Errorf("cannot safely update %q: server identity is missing or ambiguous at index %d", oldName, start+offset)
			}
			if isExpanded {
				digits := strings.TrimPrefix(suffix, "_")
				if width == 0 {
					width = len(digits)
				} else if digits != fmt.Sprintf("%0*d", width, start+offset) {
					return nil, fmt.Errorf("cannot safely update %q: inconsistent nickname padding", oldName)
				}
			}
			target := newName + suffix
			if targets[target] {
				return nil, fmt.Errorf("cannot safely update: duplicate target nickname %q", target)
			}
			targets[target], used[matchedID] = true, true
			updates = append(updates, bulkServerUpdate{matchedID, matched, target, old, next})
		}
	}
	if len(used) != len(current) {
		return nil, fmt.Errorf("cannot safely update: managed server identities do not match the previous configuration")
	}
	return updates, nil
}

func bulkServerNameSuffix(name, oldName, newName string, index int, expanded bool) (string, bool) {
	for _, prefix := range []string{oldName, newName} {
		if !expanded {
			if name == prefix {
				return "", true
			}
			continue
		}
		prefix += "_"
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		digits := strings.TrimPrefix(name, prefix)
		n, err := strconv.Atoi(digits)
		if err == nil && n == index && digits == fmt.Sprintf("%0*d", len(digits), index) {
			return "_" + digits, true
		}
	}
	return "", false
}

func updateBulkServerAttributes(ids []int, oldServers, newServers []interface{}, rec bulkServerAttributeReconciler) error {
	updates, err := planBulkServerAttributeUpdates(ids, oldServers, newServers, rec)
	if err != nil {
		return err
	}
	for _, update := range updates {
		params := gwymodel.UpdateAdminServerParams{}
		nicknameChanged := update.old["server_nickname"] != update.next["server_nickname"]
		osChanged := update.old["os_type"] != update.next["os_type"]
		optionsChanged := !reflect.DeepEqual(update.old["os_type_options"], update.next["os_type_options"])
		if nicknameChanged && update.current.Nickname != update.nickname {
			params.Nickname = update.nickname
		}
		if osChanged && update.current.OsType != update.next["os_type"].(string) {
			params.OsType = update.next["os_type"].(string)
		}
		options := update.next["os_type_options"].([]interface{})
		if (optionsChanged || params.OsType != "") && len(options) > 0 {
			for _, option := range options {
				params.OsTypeOptions = append(params.OsTypeOptions, option.(int))
			}
			if params.OsType == "" && equalBulkServerOSOptions(params.OsTypeOptions, update.current.OsTypeOptions) {
				params.OsTypeOptions = nil
			}
		}
		if params.Nickname == "" && params.OsType == "" && len(params.OsTypeOptions) == 0 {
			continue
		}
		if _, err := rec.ReconcileUpdateAdminServer(update.id, params, gwymodel.AddHostGroupsToServerParam{}); err != nil {
			return fmt.Errorf("updating server %d: %w; earlier updates may have succeeded, retry after checking storage", update.id, err)
		}
		info, err := rec.ReconcileReadAdminServer(update.id)
		if err != nil {
			return fmt.Errorf("verifying server %d after update: %w", update.id, err)
		}
		if info == nil || (nicknameChanged && info.Nickname != update.nickname) ||
			(osChanged && info.OsType != update.next["os_type"].(string)) ||
			(len(params.OsTypeOptions) > 0 && !equalBulkServerOSOptions(info.OsTypeOptions, params.OsTypeOptions)) {
			return fmt.Errorf("server %d did not report the requested attributes after update; inspect storage before retrying", update.id)
		}

	}
	return nil
}

func equalBulkServerOSOptions(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	left, right := append([]int(nil), a...), append([]int(nil), b...)
	sort.Ints(left)
	sort.Ints(right)
	return reflect.DeepEqual(left, right)
}
