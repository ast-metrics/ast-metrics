package command

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Each fixture describes a single edge from a test to production code.
// Keep the projects isolated so a resolver cannot borrow another language's
// manifest or find a similarly named type elsewhere in the test suite.
func TestImpactLanguageFixtures(t *testing.T) {
	cases := []struct {
		language, source, body, test, consumer string
		extra                                  map[string]string
	}{
		{"Go", "price.go", "package shop\nfunc Price() int {return 1}", "price_test.go", "package shop\nimport \"testing\"\nfunc TestPrice(t *testing.T){ Price() }", map[string]string{"go.mod": "module example.com/shop\n"}},
		{"Python", "price.py", "def price():\n    return 1", "test_price.py", "from price import price\n\ndef test_price():\n    assert price() == 1", nil},
		{"TypeScript", "price.ts", "export const price = () => 1;", "price.test.ts", "import { price } from './price';\ntest('price', () => expect(price()).toBe(1));", nil},
		{"Java", "shop/Price.java", "package shop;\npublic class Price {}", "shop/PriceTest.java", "package shop;\npublic class PriceTest { Price value = new Price(); }", nil},
		{"CSharp", "Price.cs", "namespace Shop { public class Price {} }", "PriceTests.cs", "using Shop;\nclass PriceTests { Price value = new Price(); }", nil},
		{"PHP", "Price.php", "<?php namespace Shop; class Price {}", "PriceTest.php", "<?php use Shop\\Price; class PriceTest { function testPrice() { new Price(); } }", nil},
		{"Ruby", "lib/price.rb", "class Price\nend", "spec/price_spec.rb", "require_relative '../lib/price'\nRSpec.describe Price do\nend", nil},
		{"Rust", "src/price.rs", "pub fn price() -> i32 {1}", "src/price_test.rs", "use crate::price::price;\n#[test] fn check(){ assert_eq!(price(),1); }", map[string]string{"Cargo.toml": "[package]\nname = \"shop\"\nversion = \"0.1.0\"\n", "src/lib.rs": "pub mod price;\n#[cfg(test)] mod price_test;"}},
		{"CPP", "price.hpp", "#pragma once\ninline int price(){return 1;}", "price_test.cpp", "#include \"price.hpp\"\nint main(){return price()!=1;}", nil},
	}
	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			dir := t.TempDir()
			writeIn(t, dir, tc.source, tc.body+"\n")
			writeIn(t, dir, tc.test, tc.consumer+"\n")
			for path, body := range tc.extra {
				writeIn(t, dir, path, body)
			}
			cmd := ImpactCommand{Root: dir, Files: []string{tc.source}}
			first := readImpact(t, cmd)
			require.Len(t, first.Tests, 1, "%+v", first)
			require.Equal(t, []string{tc.test, tc.source}, first.Tests[0].Path)
			require.Equal(t, first, readImpact(t, cmd))
		})
	}
}
