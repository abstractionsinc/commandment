package cli

import (
	"cmp"
	"slices"
)

// completionRank is transient ordering evidence, not an artifact field.
type completionRank struct {
	index    int
	priority int
	text     string
	value    string
}

func rankCompletionItem(item CompletionItem, index int) completionRank {
	text := cmp.Or(item.SortText, item.Value)
	rank := completionRank{
		index:    index,
		priority: item.Priority,
		text:     text,
		value:    item.Value,
	}
	return rank
}

func (r completionRank) compare(other completionRank, mode CompletionRankingMode) int {
	switch mode {
	case CompletionRankingModeRelevance:
		if order := cmp.Compare(other.priority, r.priority); order != 0 {
			return order
		}
	case CompletionRankingModeLexical:
	default:
		return cmp.Compare(r.index, other.index)
	}
	if order := cmp.Compare(r.text, other.text); order != 0 {
		return order
	}
	if order := cmp.Compare(r.value, other.value); order != 0 {
		return order
	}
	return cmp.Compare(r.index, other.index)
}

func rankCompletionItems(items []CompletionItem, mode CompletionRankingMode) {
	if mode != CompletionRankingModeRelevance && mode != CompletionRankingModeLexical {
		return
	}
	if len(items) <= 1 {
		return
	}
	ranks := make([]completionRank, len(items))
	for i, item := range items {
		ranks[i] = rankCompletionItem(item, i)
	}
	compare := func(a, b completionRank) int { return a.compare(b, mode) }
	slices.SortFunc(ranks, compare)
	// The sorted ranks map each output position to its original input. Move
	// each cycle once and mark its visited positions with identity indexes.
	for i := range ranks {
		if ranks[i].index == i {
			continue
		}
		saved := items[i]
		current := i
		for {
			next := ranks[current].index
			ranks[current].index = current
			if next == i {
				items[current] = saved
				break
			}
			items[current] = items[next]
			current = next
		}
	}
}

func topCompletionItems(items []CompletionItem, mode CompletionRankingMode, limit int) []CompletionItem {
	if limit <= 0 || limit >= len(items) {
		result := append([]CompletionItem(nil), items...)
		rankCompletionItems(result, mode)
		return result
	}
	heap := make([]completionRank, 0, limit)
	compare := func(a, b completionRank) int { return a.compare(b, mode) }
	for i, item := range items {
		rank := rankCompletionItem(item, i)
		if len(heap) < limit {
			heap = append(heap, rank)
			for child := len(heap) - 1; child > 0; {
				const heapArity = 2
				parent := (child - 1) / heapArity
				if compare(heap[parent], heap[child]) >= 0 {
					break
				}
				heap[parent], heap[child] = heap[child], heap[parent]
				child = parent
			}
			continue
		}
		if compare(rank, heap[0]) >= 0 {
			continue
		}
		heap[0] = rank
		siftCompletionRanks(heap, compare)
	}
	slices.SortFunc(heap, compare)
	result := make([]CompletionItem, len(heap))
	for i, rank := range heap {
		result[i] = items[rank.index]
	}
	return result
}

func siftCompletionRanks(heap []completionRank, compare func(completionRank, completionRank) int) {
	const heapArity = 2
	parent := 0
	for {
		left := parent*heapArity + 1
		if left >= len(heap) {
			return
		}
		worst := left
		right := left + 1
		if right < len(heap) && compare(heap[left], heap[right]) < 0 {
			worst = right
		}
		if compare(heap[parent], heap[worst]) >= 0 {
			return
		}
		heap[parent], heap[worst] = heap[worst], heap[parent]
		parent = worst
	}
}
