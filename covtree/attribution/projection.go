package attribution

// ProjectToLines projects edges onto source lines. For each line touched by
// any edge's block range, it returns the maximum count across all touching
// blocks. Lines are a display projection; blocks are canonical.
func ProjectToLines(edges []Edge) map[int]uint32 {
	if len(edges) == 0 {
		return nil
	}
	lines := make(map[int]uint32)
	for _, e := range edges {
		for line := e.Block.StartLine; line <= e.Block.EndLine; line++ {
			l := int(line)
			prev, ok := lines[l]
			if !ok || e.Count > prev {
				lines[l] = e.Count
			}
		}
	}
	return lines
}
