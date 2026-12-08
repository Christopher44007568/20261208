package dqrulebench

import "sort"

// ListReviews returns review items, optionally filtered by status.
func (b *Bench) ListReviews(statusFilter string) []ReviewItem {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]ReviewItem, 0, len(b.reviewOrder))
	for _, id := range b.reviewOrder {
		item := b.reviews[id]
		if statusFilter == "" || item.Status == statusFilter {
			out = append(out, *item)
		}
	}
	return out
}

// CompletedReviews returns items that passed confirmation and entered the
// completion list.
func (b *Bench) CompletedReviews() []ReviewItem {
	return b.ListReviews(ReviewConfirmed)
}

// ConfirmReview moves a pending item into the completed list only when its
// original object still exists. Deleted source objects reject confirmation
// with source_object_deleted and mark the item invalidated.
func (b *Bench) ConfirmReview(id string) (*ReviewItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	item, ok := b.reviews[id]
	if !ok {
		return nil, ErrNotFound
	}
	if item.Status == ReviewConfirmed {
		cp := *item
		return &cp, nil
	}
	if item.Status == ReviewInvalidated {
		return nil, &APIError{
			Code:    CodeSourceObjectDeleted,
			HTTP:    409,
			Message: "原始对象已删除，待确认内容不能进入完成列表",
			Details: map[string]any{"invalidated": []string{item.ID}, "objectId": item.ObjectID},
		}
	}
	if !b.store.ObjectExists(item.ObjectID) {
		item.Status = ReviewInvalidated
		item.Reason = CodeSourceObjectDeleted
		item.UpdatedAt = timestamp(b.now())
		return nil, &APIError{
			Code:    CodeSourceObjectDeleted,
			HTTP:    409,
			Message: "原始对象已删除，待确认内容不能进入完成列表",
			Details: map[string]any{"invalidated": []string{item.ID}, "objectId": item.ObjectID},
		}
	}
	item.Status = ReviewConfirmed
	item.UpdatedAt = timestamp(b.now())
	cp := *item
	return &cp, nil
}

// RejectReview dismisses a pending item without completing it.
func (b *Bench) RejectReview(id string) (*ReviewItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	item, ok := b.reviews[id]
	if !ok {
		return nil, ErrNotFound
	}
	item.Status = ReviewRejected
	item.UpdatedAt = timestamp(b.now())
	cp := *item
	return &cp, nil
}

// InvalidateObjects marks every pending item referencing one of the given
// original objects as invalidated. Returns the invalidated item IDs in order.
func (b *Bench) InvalidateObjects(objectIDs ...string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	want := map[string]bool{}
	for _, id := range objectIDs {
		want[id] = true
	}
	invalidated := []string{}
	for _, rid := range b.reviewOrder {
		item := b.reviews[rid]
		if item.Status == ReviewPending && want[item.ObjectID] {
			item.Status = ReviewInvalidated
			item.Reason = CodeSourceObjectDeleted
			item.UpdatedAt = timestamp(b.now())
			invalidated = append(invalidated, item.ID)
		}
	}
	sort.Strings(invalidated)
	return invalidated
}
