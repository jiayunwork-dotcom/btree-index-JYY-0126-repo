// freelist.go supplements pager.go with additional free-list management
// utilities for diagnostics and defragmentation analysis.
package pager

// FreeListInfo contains diagnostic information about the free page chain.
type FreeListInfo struct {
	// Head is the page id of the first free page in the chain.
	Head PageID
	// Count is the number of free pages.
	Count int
	// Chain contains all page ids in the free list order.
	Chain []PageID
}

// FreeListDiag scans the free-list chain and returns diagnostic information.
// This is useful for debugging and defragmentation analysis.
func (p *Pager) FreeListDiag() (*FreeListInfo, error) {
	info := &FreeListInfo{
		Head:  p.freeHead,
		Count: p.freeCount,
	}
	cur := p.freeHead
	visited := make(map[PageID]bool)
	for cur != 0 {
		if visited[cur] {
			// Circular reference detected.
			break
		}
		visited[cur] = true
		info.Chain = append(info.Chain, cur)
		buf, err := p.ReadPage(cur)
		if err != nil {
			return nil, err
		}
		next := PageID(leU32(buf[0:4]))
		cur = next
	}
	return info, nil
}

// leU32 reads a little-endian uint32 from a 4-byte slice.
func leU32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// FragmentationRatio returns the fraction of allocated pages that are free,
// as a float64 between 0 and 1. A higher value indicates more wasted space.
func (p *Pager) FragmentationRatio() float64 {
	if p.numPages <= 1 {
		return 0
	}
	usable := p.numPages - 1 // exclude header page
	if usable == 0 {
		return 0
	}
	return float64(p.freeCount) / float64(usable)
}

// UsedPages returns the number of pages that are actively in use (total minus
// header minus free).
func (p *Pager) UsedPages() int {
	used := p.numPages - 1 - p.freeCount
	if used < 0 {
		return 0
	}
	return used
}

// FileBytes returns the total size of the pager file in bytes.
func (p *Pager) FileBytes() int64 {
	return int64(p.numPages) * int64(p.pageSize)
}

// UsedBytes returns the byte count occupied by in-use pages.
func (p *Pager) UsedBytes() int64 {
	return int64(p.UsedPages()) * int64(p.pageSize)
}

// FreeBytes returns the byte count occupied by free pages.
func (p *Pager) FreeBytes() int64 {
	return int64(p.freeCount) * int64(p.pageSize)
}
