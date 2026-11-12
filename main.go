package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JeffFaer/go-stdlib-ext/morecmp"
	gmail "google.golang.org/api/gmail/v1"
)

func main() {
	fmt.Println("vim-go")
}

type Bucket struct {
	Name, Query string
	Buckets     []Bucket
}

func convertBuckets(buckets []Bucket) []gmail.Filter {
	var filters []filterAndDeps
	for _, b := range buckets {
		f, more := convertBucket("", b)
		filters = append(filters, f)
		filters = append(filters, more...)
	}

	ordered := topologicalSort(filters, morecmp.Comparing(filterAndDeps.key))
	ret := make([]gmail.Filter, len(ordered))
	for i, f := range ordered {
		ret[i] = gmail.Filter{
			Criteria: &gmail.FilterCriteria{
				Query: f.query,
			},
			Action: &gmail.FilterAction{
				AddLabelIds: []string{f.name},
			},
		}
	}

	return ret
}

func convertBucket(parent string, bucket Bucket) (filterAndDeps, []filterAndDeps) {
	name := bucket.Name
	if parent != "" {
		name = concatName(parent, name)
	}

	baseFilter := filterAndDeps{
		name:  name,
		query: bucket.Query,
		deps:  parseDeps(bucket.Query),
	}
	if parent != "" {
		baseFilter.query = "(" + baseFilter.query + ")"
	}
	if len(bucket.Buckets) == 0 {
		return baseFilter, nil
	}

	baseFilter.name = internalName(baseFilter.name)

	var others []filterAndDeps
	childNegAgg := ""
	var childNegDepsAgg []string
	for _, bucket := range bucket.Buckets {
		child, more := convertBucket(name, bucket)
		child.query = fmt.Sprintf("label:%s %s%s", baseFilter.name, child.query, childNegAgg)
		child.deps = append([]string{baseFilter.name}, child.deps...)
		child.deps = append(child.deps, childNegDepsAgg...)

		others = append(others, child)
		others = append(others, more...)

		childLabel := child.name
		childNegAgg += " -label:" + childLabel
		childNegDepsAgg = append(childNegDepsAgg, childLabel)
	}

	others = append([]filterAndDeps{{
		name:  name,
		query: "label:" + baseFilter.name + childNegAgg,
		deps:  append([]string{baseFilter.name}, childNegDepsAgg...),
	}}, others...)
	return baseFilter, others
}

func concatName(parts ...string) string {
	return strings.Join(parts, "/")
}

func internalName(name string) string {
	return concatName("zzz/inbox-at-home", name)
}

var labelRegex = regexp.MustCompile(`\blabel:(.+?)\b`)

func parseDeps(query string) []string {
	ms := labelRegex.FindAllStringSubmatch(query, -1)
	ret := make([]string, len(ms))
	for i, m := range ms {
		ret[i] = m[1]
	}
	return ret
}

type filterAndDeps struct {
	name  string
	query string
	deps  []string
}

func (f filterAndDeps) key() string {
	return f.name
}

func (f filterAndDeps) inNeighbors() []string {
	return f.deps
}

type node[T comparable] interface {
	key() T
	inNeighbors() []T
}

func topologicalSort[T comparable, N node[T]](nodes []N, tiebreaker morecmp.CmpFunc[N]) []N {
	byKey := make(map[T]N, len(nodes))
	inDeg := make(map[T]int, len(nodes))
	outNeighbors := make(map[T][]T, len(nodes))
	var eligible []N
	for _, n := range nodes {
		byKey[n.key()] = n

		inDeg[n.key()] = len(n.inNeighbors())
		if inDeg[n.key()] == 0 {
			eligible = append(eligible, n)
		}

		for _, m := range n.inNeighbors() {
			outNeighbors[m] = append(outNeighbors[m], n.key())
		}
	}

	ret := make([]N, 0, len(nodes))
	for len(eligible) != 0 {
		slices.SortStableFunc(eligible, tiebreaker)
		i := len(ret)
		ret = append(ret, eligible...)
		eligible = eligible[:0]
		for _, e := range ret[i:] {
			for _, n := range outNeighbors[e.key()] {
				inDeg[n]--
				if inDeg[n] == 0 {
					eligible = append(eligible, byKey[n])
				}
			}
		}
	}

	if len(ret) != len(nodes) {
		panic(fmt.Errorf("nodes contained a cycle"))
	}

	return ret
}
