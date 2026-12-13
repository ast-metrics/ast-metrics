package java

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax Java gained since 15, with the version that added it.
func TestModernJavaSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &JavaRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "text block (15)",
			Code: `package report;

class Query {
    String all() {
        return """
            select name
              from file
             where language = 'java'
            """;
    }
}`,
			Classes:   []string{"Query"},
			Functions: []string{"all"},
		},
		{
			Name: "record (16)",
			Code: `package report;

record Point(int x, int y) {
    Point {
        if (x < 0) {
            throw new IllegalArgumentException("negative");
        }
    }

    int distance() {
        return Math.abs(x) + Math.abs(y);
    }
}`,
			Classes:   []string{"Point"},
			Functions: []string{"distance"},
		},
		{
			Name: "pattern matching for instanceof (16)",
			Code: `package report;

class Length {
    int of(Object value) {
        if (value instanceof String text && !text.isEmpty()) {
            return text.length();
        }
        return 0;
    }
}`,
			Classes:   []string{"Length"},
			Functions: []string{"of"},
		},
		{
			Name: "sealed interface and permits (17)",
			Code: `package report;

sealed interface Shape permits Circle, Square {
    double area();
}

final class Circle implements Shape {
    public double area() {
        return 3.14;
    }
}

non-sealed class Square implements Shape {
    public double area() {
        return 1.0;
    }
}`,
			Classes:   []string{"Circle", "Square"},
			Functions: []string{"area", "area", "area"},
		},
		{
			Name: "switch over patterns with a guard (21)",
			Code: `package report;

class Describe {
    String of(Object value) {
        return switch (value) {
            case Integer count when count > 10 -> "many";
            case Integer count -> "few";
            case String text -> text;
            case null -> "none";
            default -> "other";
        };
    }
}`,
			Classes:   []string{"Describe"},
			Functions: []string{"of"},
		},
		{
			Name: "record pattern (21)",
			Code: `package report;

class Origin {
    boolean at(Object value) {
        return switch (value) {
            case Point(int x, int y) -> x == 0 && y == 0;
            case Line(Point(var x1, var y1), Point p2) -> x1 == 0;
            default -> false;
        };
    }
}`,
			Classes:   []string{"Origin"},
			Functions: []string{"at"},
		},
		{
			Name: "unnamed variable (22)",
			Code: `package report;

class Count {
    int of(Iterable<String> rows) {
        int total = 0;
        for (String _ : rows) {
            total++;
        }
        try {
            total += 1;
        } catch (RuntimeException _) {
            total = 0;
        }
        return total;
    }
}`,
			Classes:   []string{"Count"},
			Functions: []string{"of"},
		},
		{
			Name: "statement before super, flexible constructor bodies (25)",
			Code: `package report;

class Positive extends Number {
    private final int value;

    Positive(int value) {
        if (value < 0) {
            throw new IllegalArgumentException("negative");
        }
        super();
        this.value = value;
    }

    public int intValue() {
        return value;
    }
}`,
			Gap: "tree-sitter-java 0.23.5 still expects super() to open the constructor",
		},
		{
			Name: "module import declaration (25)",
			Code: `import module java.base;

class Main {
    void run() {
        List.of("a").forEach(System.out::println);
    }
}`,
			Gap: "tree-sitter-java 0.23.5 reads no import of a module, only of a type or a package",
		},
		{
			Name: "compact source file with an instance main method (25)",
			Code: `void main() {
    IO.println("hello");
}`,
			Functions: []string{"main"},
		},
	})
}
