package analyzer

import (
	cppdeps "github.com/ast-metrics/ast-metrics/internal/engine/cpp/deps"
	csharpdeps "github.com/ast-metrics/ast-metrics/internal/engine/csharp/deps"
	golangdeps "github.com/ast-metrics/ast-metrics/internal/engine/golang/deps"
	javadeps "github.com/ast-metrics/ast-metrics/internal/engine/java/deps"
	phpdeps "github.com/ast-metrics/ast-metrics/internal/engine/php/deps"
	pythondeps "github.com/ast-metrics/ast-metrics/internal/engine/python/deps"
	rubydeps "github.com/ast-metrics/ast-metrics/internal/engine/ruby/deps"
	rustdeps "github.com/ast-metrics/ast-metrics/internal/engine/rust/deps"
	typescriptdeps "github.com/ast-metrics/ast-metrics/internal/engine/typescript/deps"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// FileDependencies resolves the imports of the given files against each other
// with the standard resolver of every supported language. It is the graph the
// aggregator builds, without the rest of the aggregation.
func FileDependencies(files []*pb.File) FileDependencyGraph {
	return resolveFileDependencies(files,
		typescriptdeps.NewFileDependencyResolver(),
		golangdeps.NewFileDependencyResolver(),
		javadeps.NewFileDependencyResolver(),
		csharpdeps.NewFileDependencyResolver(),
		rustdeps.NewFileDependencyResolver(),
		pythondeps.NewFileDependencyResolver(),
		rubydeps.NewFileDependencyResolver(),
	)
}

// AllFileDependencies is FileDependencies with the resolver of every
// language the aggregator knows, PHP and C++ included.
func AllFileDependencies(files []*pb.File) FileDependencyGraph {
	return resolveFileDependencies(files,
		cppdeps.NewFileDependencyResolver(),
		phpdeps.NewFileDependencyResolver(),
		typescriptdeps.NewFileDependencyResolver(),
		golangdeps.NewFileDependencyResolver(),
		javadeps.NewFileDependencyResolver(),
		csharpdeps.NewFileDependencyResolver(),
		rustdeps.NewFileDependencyResolver(),
		pythondeps.NewFileDependencyResolver(),
		rubydeps.NewFileDependencyResolver(),
	)
}
