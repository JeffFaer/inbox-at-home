package bucket

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JeffFaer/go-stdlib-ext/morecmp"
)

type Bucket struct {
	Name, Query string
	Actions     Actions
	Buckets     []Bucket
}

type Actions struct {
	MarkAsRead bool `yaml:"mark-as-read"`
	Archive    bool
}

type Filter struct {
	LabelName string
	Query     string
	Actions   Actions
}

func Flatten(buckets []Bucket) []Filter {
	var filters []filterAndDeps
	for _, b := range buckets {
		f, more := flatten("", b)
		filters = append(filters, f)
		filters = append(filters, more...)
	}

	ordered := topologicalSort(filters, morecmp.Comparing(filterAndDeps.key))
	ret := make([]Filter, len(ordered))
	for i, f := range ordered {
		ret[i] = f.Filter
	}

	return ret
}

func flatten(parent string, bucket Bucket) (filterAndDeps, []filterAndDeps) {
	name := bucket.Name
	if parent != "" {
		name = concatName(parent, name)
	}

	baseFilter := filterAndDeps{
		Filter: Filter{
			LabelName: name,
			Query:     bucket.Query,
		},
		deps: parseDeps(bucket.Query),
	}
	if parent != "" {
		baseFilter.Query = "(" + baseFilter.Query + ")"
	}
	if len(bucket.Buckets) == 0 {
		baseFilter.Actions = bucket.Actions
		return baseFilter, nil
	}

	baseFilter.LabelName = InternalLabelName(baseFilter.LabelName)

	var others []filterAndDeps
	childNegAgg := ""
	var childNegDepsAgg []string
	for _, bucket := range bucket.Buckets {
		child, more := flatten(name, bucket)
		child.Query = fmt.Sprintf("label:%s %s%s", baseFilter.LabelName, child.Query, childNegAgg)
		child.deps = append([]string{baseFilter.LabelName}, child.deps...)
		child.deps = append(child.deps, childNegDepsAgg...)

		others = append(others, child)
		others = append(others, more...)

		childLabel := child.LabelName
		childNegAgg += " -label:" + childLabel
		childNegDepsAgg = append(childNegDepsAgg, childLabel)
	}

	others = append([]filterAndDeps{{
		Filter: Filter{
			LabelName: name,
			Query:     "label:" + baseFilter.LabelName + childNegAgg,
			Actions:   bucket.Actions,
		},
		deps: append([]string{baseFilter.LabelName}, childNegDepsAgg...),
	}}, others...)
	return baseFilter, others
}

func concatName(parts ...string) string {
	return strings.Join(parts, "/")
}

const InternalLabelPrefix = "zzz/inbox-at-home"

// InternalFilterName creates a new inbox-at-home "internal" label name for the given label name.
func InternalLabelName(name string) string {
	return concatName(InternalLabelPrefix, name)
}

// IsInternalLabelName determines whether the given label name is an inbox-at-home "internal" label name.
func IsInternalLabelName(name string) bool {
	return strings.HasPrefix(name, InternalLabelPrefix)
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
	Filter
	deps []string
}

func (f filterAndDeps) key() string {
	return f.LabelName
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
