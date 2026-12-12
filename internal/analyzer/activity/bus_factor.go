package analyzer

import (
	"sort"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
)

type BusFactor struct {
}

func NewBusFactor() *BusFactor {
	return &BusFactor{}
}

func (busFactor *BusFactor) Calculate(aggregate *analyzer.Aggregated) {
	// Cf. https://chaoss.community/kb/metric-bus-factor/

	// count commits of all committers, by commiters
	files := aggregate.ConcernedFiles
	commits := make(map[string]int)
	for _, file := range files {

		if file.Commits == nil {
			continue
		}

		for _, commit := range file.Commits.Commits {

			// Exclude commits with no author or from noreply@github.com
			if commit.Author == "" || commit.Author == "noreply@github.com" {
				continue
			}

			if _, ok := commits[commit.Author]; !ok {
				commits[commit.Author] = 0
			}

			commits[commit.Author]++
		}
	}

	// sort committers by commits count
	type kv struct {
		Key   string
		Value int
	}
	var ss []kv
	for k, v := range commits {
		ss = append(ss, kv{k, v})
	}
	sort.Slice(ss, func(i, j int) bool {
		if ss[i].Value != ss[j].Value {
			return ss[i].Value > ss[j].Value
		}
		return ss[i].Key < ss[j].Key
	})

	// calculate bus factor
	resultBusFactor := 0
	// 50% sum of commits value
	midPercentBoundary := 0
	totalCommits := 0
	for _, kv := range ss {
		midPercentBoundary += kv.Value
		totalCommits += kv.Value
	}
	midPercentBoundary = midPercentBoundary / 2

	sum := 0
	for _, kv := range ss {
		sum += kv.Value
		resultBusFactor++
		if sum >= midPercentBoundary {
			break
		}
	}

	// Addresses collected by the git analyzer, used to resolve avatars
	emailByAuthor := make(map[string]string)
	for _, gitAnalysis := range aggregate.ResultOfGitAnalysis {
		for author, email := range gitAnalysis.AuthorEmails {
			if _, known := emailByAuthor[author]; !known {
				emailByAuthor[author] = email
			}
		}
	}

	// keep only top 4 committers
	aggregate.TopCommitters = make([]analyzer.TopCommitter, 0)
	for i, kv := range ss {
		if i > 3 {
			break
		}
		percentage := 0.0
		if totalCommits > 0 {
			percentage = (float64(kv.Value) / float64(totalCommits)) * 100.0
		}
		commiter := analyzer.TopCommitter{
			Name:       kv.Key,
			Email:      emailByAuthor[kv.Key],
			Count:      kv.Value,
			Percentage: percentage,
		}
		aggregate.TopCommitters = append(aggregate.TopCommitters, commiter)
	}

	aggregate.BusFactor = resultBusFactor
}
