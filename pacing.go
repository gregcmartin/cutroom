package main

import (
	"math"
	"sort"
	"strings"
)

// Maintain a small frontier of alternatives at each duration. Paths share
// immutable prefixes, so long timelines don't require a full copy per state.
type pathNode struct {
	prev        *pathNode
	clip        Clip
	time, value float64
}

func fit(p Plan, shots []Shot, byID map[int]Shot) [][]Clip {
	chosen := map[int]Clip{}
	for _, c := range p.Clips {
		chosen[c.ID] = c
	}
	pool := p.Clips
	if duration(pool) < p.Target*.95 {
		pool = nil
		for _, s := range shots {
			c, ok := chosen[s.ID]
			if !ok {
				c = Clip{s.ID, s.In, s.Out, *s.Focus, s.Description}
			}
			pool = append(pool, c)
		}
	}
	step := max(.1, p.Target/750)
	limit := int(math.Ceil(p.Target * 1.12 / step))
	frontier := make([][]*pathNode, limit+1)
	frontier[0] = []*pathNode{{}}
	var best *pathNode
	for _, c := range pool {
		d := c.Out - c.In
		if best == nil || math.Abs(d-p.Target) < math.Abs(best.time-p.Target) {
			best = &pathNode{clip: c, time: d}
		}
		s := byID[c.ID]
		worth := float64(s.Score) / 10
		if _, ok := chosen[c.ID]; ok {
			worth += 1
		}
		if c.ID == p.Clips[0].ID || c.ID == p.Clips[len(p.Clips)-1].ID {
			worth += 1.4
		}
		for k := limit; k >= 0; k-- {
			for _, prev := range frontier[k] {
				t := prev.time + d
				bin := max(k+1, int(math.Round(t/step)))
				if bin > limit {
					continue
				}
				v := prev.value + worth*math.Sqrt(d)
				if prev.clip.ID == c.ID-1 && prev.clip.ID != 0 {
					v += 1.5
				} else {
					low := strings.ToLower(s.Speech)
					for _, prefix := range []string{"it ", "it's ", "this data ", "these ", "its ", "they ", "that ", "he ", "she "} {
						if strings.HasPrefix(low, prefix) {
							v -= 3
							break
						}
					}
				}
				paths := frontier[bin]
				if len(paths) == 4 && paths[3].value >= v {
					continue
				}
				node := &pathNode{prev, c, t, v}
				paths = append(paths, node)
				for i := len(paths) - 1; i > 0 && paths[i].value > paths[i-1].value; i-- {
					paths[i], paths[i-1] = paths[i-1], paths[i]
				}
				frontier[bin] = paths[:min(len(paths), 4)]
			}
		}
	}
	candidates := []*pathNode{best}
	for _, v := range frontier[1:] {
		candidates = append(candidates, v...)
	}
	delta := func(n *pathNode) float64 { return math.Abs(n.time - p.Target) }
	sort.SliceStable(candidates, func(i, j int) bool { return delta(candidates[i]) < delta(candidates[j]) })
	tolerance := max(.4, min(2, p.Target*.025), delta(candidates[0]))
	end := sort.Search(len(candidates), func(i int) bool { return delta(candidates[i]) > tolerance })
	candidates = candidates[:end]
	rank := func(n *pathNode) float64 { return n.value - 2*delta(n) }
	sort.SliceStable(candidates, func(i, j int) bool { return rank(candidates[i]) > rank(candidates[j]) })
	var variants [][]Clip
	seen := map[string]bool{}
	for _, n := range candidates {
		var v []Clip
		for ; n != nil && n.clip.ID != 0; n = n.prev {
			v = append(v, n.clip)
		}
		for a, b := 0, len(v)-1; a < b; a, b = a+1, b-1 {
			v[a], v[b] = v[b], v[a]
		}
		key := hash(v)
		if !seen[key] {
			variants = append(variants, v)
			seen[key] = true
		}
		if len(variants) == 10 {
			break
		}
	}
	return variants
}
