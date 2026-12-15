package downloads

import "testing"

// TestFindTaskPrefersStrongestIdentifier locks in the resolution rule: a
// known numeric id is matched exclusively, so an older task with the same URL
// cannot stand in for a newly queued task that has not appeared yet.
func TestFindTaskPrefersStrongestIdentifier(t *testing.T) {
	old := Task{ID: 1, TaskID: "old", DownloadURL: "https://example.org/x.iso"}
	newer := Task{ID: 3, TaskID: "new", DownloadURL: "https://example.org/x.iso"}

	if got := findTask([]Task{old, newer}, taskRef{id: 3, url: old.DownloadURL}); got == nil || got.ID != 3 {
		t.Errorf("id match = %+v, want task 3", got)
	}
	if got := findTask([]Task{old}, taskRef{id: 3, url: old.DownloadURL}); got != nil {
		t.Errorf("id match with the new task absent = %+v, want nil rather than the older task", got)
	}
	if got := findTask([]Task{old, newer}, taskRef{taskID: "new", url: old.DownloadURL}); got == nil || got.ID != 3 {
		t.Errorf("task_id match = %+v, want task 3", got)
	}
	if got := findTask([]Task{old, newer}, taskRef{url: old.DownloadURL}); got == nil || got.ID != 3 {
		t.Errorf("url fallback = %+v, want the newest task", got)
	}
}
