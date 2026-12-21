package content

// PrunePlan says which revisions to drop so that at most MaxRevisions remain. published lists the
// revisions oldest first, and it returns their positions in that order. The latest published
// revision is kept even when it is old, so a record can always be restored to what was live.
func PrunePlan(published []bool) []int {
	if len(published) <= MaxRevisions {
		return nil
	}
	latest := -1
	for i, p := range published {
		if p {
			latest = i
		}
	}
	drop := len(published) - MaxRevisions
	var out []int
	for i := range drop {
		if i != latest {
			out = append(out, i)
		}
	}
	return out
}
