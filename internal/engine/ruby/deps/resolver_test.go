package deps

import (
	"path/filepath"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
)

func TestRequireRelativeResolvesBesideTheFile(t *testing.T) {
	root := t.TempDir()
	relay := filepath.Join(root, "include", "relay.rb")
	controller := filepath.Join(root, "src", "controller.rb")
	source := &pb.File{
		Path:                controller,
		ProgrammingLanguage: Language,
		Stmts: &pb.Stmts{StmtExternalDependencies: []*pb.StmtExternalDependency{{
			Namespace:    "../include/relay",
			FunctionName: requireRelativeKind,
		}}},
	}
	target := &pb.File{Path: relay, ProgrammingLanguage: Language, Stmts: &pb.Stmts{}}
	resolver := NewFileDependencyResolver().ForFiles([]*pb.File{source, target})
	got, handled := resolver.Resolve(source, source.Stmts.StmtExternalDependencies[0])
	if !handled {
		t.Fatal("require_relative was not claimed")
	}
	if len(got) != 1 || got[0] != relay {
		t.Fatalf("resolved to %v, want %s", got, relay)
	}
}

func TestDottedRequireIsNotRelative(t *testing.T) {
	root := t.TempDir()
	foo := filepath.Join(root, "foo.rb")
	app := filepath.Join(root, "app.rb")
	source := &pb.File{
		Path:                app,
		ProgrammingLanguage: Language,
		Stmts: &pb.Stmts{StmtExternalDependencies: []*pb.StmtExternalDependency{{
			Namespace:    "./foo",
			FunctionName: "require",
		}}},
	}
	target := &pb.File{Path: foo, ProgrammingLanguage: Language, Stmts: &pb.Stmts{}}
	scoped := NewFileDependencyResolver().ForFiles([]*pb.File{source, target})
	got, handled := scoped.Resolve(source, source.Stmts.StmtExternalDependencies[0])
	if !handled {
		t.Fatal("require was not claimed")
	}
	if len(got) != 0 {
		t.Fatalf("dotted require resolved to %v; only require_relative is file-relative", got)
	}
	teller := scoped.(interface {
		IsLibrary(*pb.File, string) bool
	})
	if !teller.IsLibrary(source, "./foo") {
		t.Fatal("./foo should count as a library require, not a project-relative one")
	}
}

func TestAmbiguousConstantStaysUnresolved(t *testing.T) {
	a := &pb.File{
		Path:                "/app/a.rb",
		ProgrammingLanguage: Language,
		Stmts:               &pb.Stmts{StmtClass: []*pb.StmtClass{{Name: &pb.Name{Short: "Error", Qualified: "A::Error"}}}},
	}
	b := &pb.File{
		Path:                "/app/b.rb",
		ProgrammingLanguage: Language,
		Stmts:               &pb.Stmts{StmtClass: []*pb.StmtClass{{Name: &pb.Name{Short: "Error", Qualified: "B::Error"}}}},
	}
	use := &pb.File{
		Path:                "/app/use.rb",
		ProgrammingLanguage: Language,
		Stmts:               &pb.Stmts{StmtExternalDependencies: []*pb.StmtExternalDependency{{ClassName: "Error"}}},
	}
	scoped := NewFileDependencyResolver().ForFiles([]*pb.File{a, b, use})
	got, handled := scoped.Resolve(use, use.Stmts.StmtExternalDependencies[0])
	if !handled {
		t.Fatal("constant was not claimed")
	}
	if len(got) != 0 {
		t.Fatalf("ambiguous Error resolved to %v", got)
	}

	only := &pb.File{
		Path:                "/app/only.rb",
		ProgrammingLanguage: Language,
		Stmts:               &pb.Stmts{StmtClass: []*pb.StmtClass{{Name: &pb.Name{Short: "Clock", Qualified: "Clock"}}}},
	}
	reader := &pb.File{
		Path:                "/app/reader.rb",
		ProgrammingLanguage: Language,
		Stmts:               &pb.Stmts{StmtExternalDependencies: []*pb.StmtExternalDependency{{ClassName: "Clock"}}},
	}
	scoped = NewFileDependencyResolver().ForFiles([]*pb.File{only, reader})
	got, handled = scoped.Resolve(reader, reader.Stmts.StmtExternalDependencies[0])
	if !handled || len(got) != 1 || got[0] != only.Path {
		t.Fatalf("unique Clock resolved to %v", got)
	}
}

func TestQualifiedForeignConstantDoesNotFallBackToShortName(t *testing.T) {
	user := &pb.File{
		Path:                "/app/user.rb",
		ProgrammingLanguage: Language,
		Stmts:               &pb.Stmts{StmtClass: []*pb.StmtClass{{Name: &pb.Name{Short: "User", Qualified: "User"}}}},
	}
	svc := &pb.File{
		Path:                "/app/svc.rb",
		ProgrammingLanguage: Language,
		Stmts: &pb.Stmts{StmtExternalDependencies: []*pb.StmtExternalDependency{{
			ClassName: "User",
			Namespace: "SomeGem",
		}}},
	}
	scoped := NewFileDependencyResolver().ForFiles([]*pb.File{user, svc})
	got, handled := scoped.Resolve(svc, svc.Stmts.StmtExternalDependencies[0])
	if !handled {
		t.Fatal("constant was not claimed")
	}
	if len(got) != 0 {
		t.Fatalf("SomeGem::User resolved to %v; a foreign namespace must not fall back to the project's User", got)
	}
}

func TestBareRequireIsAStandardLibrary(t *testing.T) {
	source := &pb.File{
		Path:                "/app/app.rb",
		ProgrammingLanguage: Language,
		Stmts: &pb.Stmts{StmtExternalDependencies: []*pb.StmtExternalDependency{{
			Namespace:    "json",
			FunctionName: "require",
		}}},
	}
	scoped := NewFileDependencyResolver().ForFiles([]*pb.File{source})
	got, handled := scoped.Resolve(source, source.Stmts.StmtExternalDependencies[0])
	if !handled || len(got) != 0 {
		t.Fatalf("bare require resolved to %v", got)
	}
	teller := scoped.(interface {
		IsLibrary(*pb.File, string) bool
		IsStandardLibrary(string) bool
	})
	if !teller.IsLibrary(source, "json") || !teller.IsStandardLibrary("json") {
		t.Fatal("json should be the standard library")
	}
}
