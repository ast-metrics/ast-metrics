package analyzer

import (
	"reflect"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

func TestBusFactorCalculate(t *testing.T) {
	tests := []struct {
		name     string
		files    []*pb.File
		expected analyzer.Aggregated
	}{
		{
			name:  "Test with no commits",
			files: []*pb.File{},
			expected: analyzer.Aggregated{
				TopCommitters: []analyzer.TopCommitter{},
				BusFactor:     0,
			},
		},
		{
			name: "Test with one committer",
			files: []*pb.File{
				{
					Commits: &pb.Commits{
						Commits: []*pb.Commit{
							{Author: "author1"},
						},
					},
				},
			},
			expected: analyzer.Aggregated{
				TopCommitters: []analyzer.TopCommitter{
					{Name: "author1", Count: 1, Percentage: 100.0},
				},
				BusFactor: 1,
			},
		},
		{
			name: "Test with multiple committers",
			files: []*pb.File{
				{
					Commits: &pb.Commits{
						Commits: []*pb.Commit{
							{Author: "author1"},
							{Author: "author2"},
							{Author: "author1"},
						},
					},
				},
			},
			expected: analyzer.Aggregated{
				TopCommitters: []analyzer.TopCommitter{
					{Name: "author1", Count: 2, Percentage: 66.66666666666666},
					{Name: "author2", Count: 1, Percentage: 33.33333333333333},
				},
				BusFactor: 1,
			},
		},
		{
			name: "Test with excluded committers",
			files: []*pb.File{
				{
					Commits: &pb.Commits{
						Commits: []*pb.Commit{
							{Author: "author1"},
							{Author: "noreply@github.com"},
							{Author: ""},
						},
					},
				},
			},
			expected: analyzer.Aggregated{
				TopCommitters: []analyzer.TopCommitter{
					{Name: "author1", Count: 1, Percentage: 100.0},
				},
				BusFactor: 1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			busFactor := &BusFactor{}
			aggregate := &analyzer.Aggregated{
				ConcernedFiles: tt.files,
			}
			busFactor.Calculate(aggregate)

			if !reflect.DeepEqual(aggregate.TopCommitters, tt.expected.TopCommitters) {
				t.Errorf("TopCommitters = %v, want %v", aggregate.TopCommitters, tt.expected.TopCommitters)
			}

			if aggregate.BusFactor != tt.expected.BusFactor {
				t.Errorf("BusFactor = %v, want %v", aggregate.BusFactor, tt.expected.BusFactor)
			}
		})
	}
}

func TestCommittersWithAsManyCommitsAreSortedByName(t *testing.T) {
	var commits []*pb.Commit
	for _, author := range []string{"d", "f", "a", "e", "c", "b"} {
		commits = append(commits, &pb.Commit{Author: author})
	}
	for range 20 {
		aggregate := analyzer.Aggregated{ConcernedFiles: []*pb.File{{Commits: &pb.Commits{Commits: commits}}}}
		NewBusFactor().Calculate(&aggregate)
		var names []string
		for _, committer := range aggregate.TopCommitters {
			names = append(names, committer.Name)
		}
		if want := []string{"a", "b", "c", "d"}; !reflect.DeepEqual(names, want) {
			t.Fatalf("got %v, want %v", names, want)
		}
	}
}
