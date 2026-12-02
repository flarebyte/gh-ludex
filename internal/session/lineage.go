package session

import "sort"

// descendantThreads follows indexed parent links from the selected root only.
// Conflicting copies of one index row leave that branch unresolved.
func descendantThreads(rootID string, candidates []Thread) ([]Thread, bool) {
	byID := make(map[string]Thread)
	conflicts := make(map[string]bool)
	incomplete := false
	for _, thread := range candidates {
		if thread.Ephemeral {
			continue
		}
		if thread.ID == "" || thread.ID == rootID || thread.ParentThreadID == "" {
			incomplete = true
			continue
		}
		if previous, ok := byID[thread.ID]; ok {
			if previous.ParentThreadID != thread.ParentThreadID || previous.Path != thread.Path {
				conflicts[thread.ID] = true
			}
			continue
		}
		byID[thread.ID] = thread
	}
	children := make(map[string][]Thread)
	for id, thread := range byID {
		if !conflicts[id] {
			children[thread.ParentThreadID] = append(children[thread.ParentThreadID], thread)
		}
	}
	queue := []string{rootID}
	var selected []Thread
	for i := 0; i < len(queue); i++ {
		branch := children[queue[i]]
		sort.Slice(branch, func(i, j int) bool { return branch[i].ID < branch[j].ID })
		for _, child := range branch {
			selected = append(selected, child)
			queue = append(queue, child.ID)
		}
	}
	return selected, incomplete || len(selected) != len(byID)
}
