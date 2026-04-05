package attribution

// Graph holds attribution edges with indexes for efficient queries.
type Graph struct {
	edges []Edge

	// byBlock indexes edges by BlockKey.
	byBlock map[BlockKey][]int
	// byAttributor indexes edges by Kind+ID.
	byAttributor map[attributorKey][]int
	// bySnapshot indexes edges by snapshot ID.
	bySnapshot map[string][]int
}

// attributorKey is a lookup key for attributors, using Kind+ID.
type attributorKey struct {
	Kind AttributorKind
	ID   string
}

// NewGraph returns an empty attribution graph.
func NewGraph() *Graph {
	return &Graph{
		byBlock:      make(map[BlockKey][]int),
		byAttributor: make(map[attributorKey][]int),
		bySnapshot:   make(map[string][]int),
	}
}

// AddEdge adds an edge to the graph.
func (g *Graph) AddEdge(e Edge) {
	idx := len(g.edges)
	g.edges = append(g.edges, e)

	g.byBlock[e.Block] = append(g.byBlock[e.Block], idx)

	ak := attributorKey{Kind: e.Attributor.Kind, ID: e.Attributor.ID}
	g.byAttributor[ak] = append(g.byAttributor[ak], idx)

	g.bySnapshot[e.SnapshotID] = append(g.bySnapshot[e.SnapshotID], idx)
}

// EdgesByBlock returns all edges for the given block.
func (g *Graph) EdgesByBlock(bk BlockKey) []Edge {
	return g.collect(g.byBlock[bk])
}

// EdgesByAttributor returns all edges matching the attributor's Kind and ID.
func (g *Graph) EdgesByAttributor(a Attributor) []Edge {
	ak := attributorKey{Kind: a.Kind, ID: a.ID}
	return g.collect(g.byAttributor[ak])
}

// EdgesBySnapshot returns all edges for the given snapshot ID.
func (g *Graph) EdgesBySnapshot(snapshotID string) []Edge {
	return g.collect(g.bySnapshot[snapshotID])
}

// Blocks returns all unique blocks in the graph.
func (g *Graph) Blocks() []BlockKey {
	blocks := make([]BlockKey, 0, len(g.byBlock))
	for bk := range g.byBlock {
		blocks = append(blocks, bk)
	}
	return blocks
}

// Attributors returns all unique attributors in the graph.
func (g *Graph) Attributors() []Attributor {
	seen := make(map[attributorKey]Attributor, len(g.byAttributor))
	for _, e := range g.edges {
		ak := attributorKey{Kind: e.Attributor.Kind, ID: e.Attributor.ID}
		if _, ok := seen[ak]; !ok {
			seen[ak] = e.Attributor
		}
	}
	result := make([]Attributor, 0, len(seen))
	for _, a := range seen {
		result = append(result, a)
	}
	return result
}

// Edges returns all edges in the graph.
func (g *Graph) Edges() []Edge {
	out := make([]Edge, len(g.edges))
	copy(out, g.edges)
	return out
}

func (g *Graph) collect(indices []int) []Edge {
	if len(indices) == 0 {
		return nil
	}
	out := make([]Edge, len(indices))
	for i, idx := range indices {
		out[i] = g.edges[idx]
	}
	return out
}
