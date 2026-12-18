package terraform

import "fmt"

// MatchBulkBlocks aligns old blocks to new blocks without assuming list order.
// A single unmatched block can be renamed only if all other blocks kept their positions.
func MatchBulkBlocks(oldBlocks, newBlocks []interface{}, nameKey string) ([]interface{}, error) {
	return matchBulkBlocks(oldBlocks, newBlocks, nameKey, false)
}

// MatchBulkVolumeBlocks permits positional renames of multiple volumes.
func MatchBulkVolumeBlocks(oldBlocks, newBlocks []interface{}) ([]interface{}, error) {
	return matchBulkBlocks(oldBlocks, newBlocks, "nickname", true)
}

func matchBulkBlocks(oldBlocks, newBlocks []interface{}, nameKey string, multipleRenames bool) ([]interface{}, error) {
	if len(oldBlocks) != len(newBlocks) {
		return nil, fmt.Errorf("adding or removing blocks is not supported")
	}
	oldByName := make(map[string]int, len(oldBlocks))
	for i, raw := range oldBlocks {
		name := raw.(map[string]interface{})[nameKey].(string)
		if name == "" {
			return nil, fmt.Errorf("existing block %d has an empty %s", i, nameKey)
		}
		if _, exists := oldByName[name]; exists {
			return nil, fmt.Errorf("duplicate existing %s %q", nameKey, name)
		}
		oldByName[name] = i
	}
	aligned := make([]interface{}, len(newBlocks))
	used := make(map[int]bool, len(oldBlocks))
	seenNew := make(map[string]bool, len(newBlocks))
	var missing []int
	reordered := false
	for i, raw := range newBlocks {
		name := raw.(map[string]interface{})[nameKey].(string)
		if name == "" || seenNew[name] {
			return nil, fmt.Errorf("new blocks contain an empty or duplicate %s %q", nameKey, name)
		}
		seenNew[name] = true
		idx, found := oldByName[name]
		if !found {
			missing = append(missing, i)
			continue
		}
		aligned[i], used[idx] = oldBlocks[idx], true
		reordered = reordered || idx != i
	}
	if len(missing) > 0 {
		if (!multipleRenames && len(missing) != 1) || reordered {
			return nil, fmt.Errorf("ambiguous %s changes: rename and reorder blocks separately", nameKey)
		}
		for _, idx := range missing {
			if used[idx] {
				return nil, fmt.Errorf("ambiguous %s change at block %d", nameKey, idx)
			}
			aligned[idx] = oldBlocks[idx]
		}
	}
	return aligned, nil
}
