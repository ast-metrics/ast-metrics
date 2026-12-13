package csharp

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax C# gained since 9, with the version that added it.
func TestModernCSharpSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &CSharpRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "record, init accessor and target-typed new (9)",
			Code: `namespace Report
{
    public record Point(int X, int Y)
    {
        public string Label { get; init; } = "";
    }

    public class Origin
    {
        private Point point = new(0, 0);

        public bool IsOrigin() => point is { X: 0, Y: 0 };
    }
}`,
			Classes:   []string{"Point", "Origin"},
			Functions: []string{"IsOrigin"},
		},
		{
			Name: "file-scoped namespace, global using and record struct (10)",
			Code: `global using System;

namespace Report;

public readonly record struct Size(int Width, int Height)
{
    public int Area() => Width * Height;
}`,
			Classes:   []string{"Size"},
			Functions: []string{"Area"},
		},
		{
			Name: "raw string literal, required member and list pattern (11)",
			Code: `namespace Report;

public class Query
{
    public required string Name { get; set; }

    public string Sql() =>
        """
        select name
          from file
        """;

    public int First(int[] values) => values switch
    {
        [var only] => only,
        [var head, .. var rest] => head + rest.Length,
        [] => 0,
    };
}`,
			Classes:   []string{"Query"},
			Functions: []string{"Sql", "First"},
		},
		{
			Name: "collection expression and primary constructor (12)",
			Code: `namespace Report;

public class Basket(int capacity)
{
    private readonly int[] seats = [1, 2, ..Extra, capacity];

    private static int[] Extra => [3, 4];

    public int Count() => seats.Length;
}`,
			Classes:   []string{"Basket"},
			Functions: []string{"Count"},
		},
		{
			Name: "params collection and implicit index access (13)",
			Code: `namespace Report;

public class Total
{
    public int Sum(params ReadOnlySpan<int> values)
    {
        int total = 0;
        foreach (int value in values)
        {
            total += value;
        }
        return total;
    }

    public int[] Last() => new int[4] { 1, 2, 3, 4 };
}`,
			Classes:   []string{"Total"},
			Functions: []string{"Sum", "Last"},
		},
		{
			Name: "field keyword (14)",
			Code: `namespace Report;

public class Version
{
    public string Number
    {
        get => field ?? "0";
        set => field = value.Trim();
    }
}`,
			Classes: []string{"Version"},
		},
		{
			Name: "extension block (14)",
			Code: `namespace Report;

public static class Strings
{
    extension(string text)
    {
        public bool IsBlank => text.Trim().Length == 0;

        public string Head(int size) => text[..size];
    }
}`,
			Classes:   []string{"Strings"},
			Functions: []string{"Head"},
		},
		{
			Name: "null-conditional assignment (14)",
			Code: `namespace Report;

public class Tag
{
    public string Name = "";

    public void Rename(Tag? tag, string name)
    {
        tag?.Name = name;
    }
}`,
			Classes:   []string{"Tag"},
			Functions: []string{"Rename"},
		},
	})
}
