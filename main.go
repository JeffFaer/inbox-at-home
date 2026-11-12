package main

import (
	"fmt"
	"regexp"
	"strings"
)

func main() {
	fmt.Println("vim-go")
}

type Bucket struct {
	Name, Query string
	Buckets     []Bucket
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
