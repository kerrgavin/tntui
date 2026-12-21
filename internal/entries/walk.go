package entries

// Walk calls fn for every node in the trees rooted at nodes, depth first,
// parents before children. If fn returns false, the node's children are
// skipped.
func Walk(nodes []Node, fn func(Node) bool) {
	for _, n := range nodes {
		if !fn(n) {
			continue
		}
		for _, children := range Children(n) {
			Walk(children, fn)
		}
	}
}

// Children returns the child node lists of n (several for tables, one per
// row plus footnotes).
func Children(n Node) []Nodes {
	switch n := n.(type) {
	case Entries:
		return []Nodes{n.Children}
	case Inset:
		return []Nodes{n.Children}
	case Quote:
		return []Nodes{n.Children}
	case List:
		return []Nodes{n.Items}
	case ListItem:
		return []Nodes{n.Children}
	case Table:
		out := make([]Nodes, 0, len(n.Rows)+1)
		out = append(out, n.Rows...)
		return append(out, n.Footnotes)
	case RollCell:
		return []Nodes{n.Entry}
	case Spellcasting:
		return []Nodes{n.Header, n.Footer}
	}
	return nil
}
