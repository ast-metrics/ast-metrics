package cpp

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax C++ gained since C++20, with the standard that added it.
func TestModernCppSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &CppRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "concept and requires clause (20)",
			Code: `namespace report {

template <typename T>
concept Countable = requires(T value) {
    { value.size() } -> std::convertible_to<std::size_t>;
};

template <Countable T>
    requires std::copyable<T>
std::size_t total(const T& value) {
    return value.size();
}

}`,
			Functions: []string{"total"},
		},
		{
			// A defaulted operator is declared, never defined: it has no body
			// to measure, hence no function of its own in the file.
			Name: "three-way comparison (20)",
			Code: `namespace report {

class Version {
public:
    auto operator<=>(const Version& other) const = default;

    bool newer(const Version& other) const {
        return (*this <=> other) > 0;
    }

private:
    int major_ = 0;
};

}`,
			Classes:   []string{"Version"},
			Functions: []string{"newer"},
		},
		{
			Name: "designated initializer (20)",
			Code: `namespace report {

struct Size {
    int width;
    int height;
};

Size make() {
    return Size{.width = 3, .height = 4};
}

}`,
			Classes:   []string{"Size"},
			Functions: []string{"make"},
		},
		{
			Name: "consteval and constinit (20)",
			Code: `namespace report {

constinit int cached = 12;

consteval int area(int width, int height) {
    return width * height;
}

}`,
			Functions: []string{"area"},
		},
		{
			Name: "coroutine (20)",
			Code: `namespace report {

Task<int> read(Stream& stream) {
    int first = co_await stream.next();
    co_return first + 1;
}

}`,
			Functions: []string{"read"},
		},
		{
			Name: "abbreviated function template (20)",
			Code: `namespace report {

void log(auto value, const auto& label) {
    (void)value;
    (void)label;
}

}`,
			Functions: []string{"log"},
		},
		{
			Name: "import of a module (20)",
			Code: `import std;
import <vector>;

namespace report {

int score(int value) {
    return value * 2;
}

}`,
			Functions: []string{"score"},
		},
		{
			Name: "module declaration (20)",
			Code: `export module report.metrics;

export int score(int value) {
    return value * 2;
}`,
			Gap: "tree-sitter-cpp 0.23.4 reads an import, but no module declaration, named or partitioned",
		},
		{
			Name: "static operator() (23)",
			Code: `namespace report {

struct Doubler {
    static int operator()(int value) {
        return value * 2;
    }
};

}`,
			Classes:   []string{"Doubler"},
			Functions: []string{"operator()"},
		},
		{
			Name: "multidimensional subscript (23)",
			Code: `namespace report {

struct Grid {
    int& operator[](int row, int column) {
        return cells[row * 4 + column];
    }

    int cells[16] = {};
};

}`,
			Classes:   []string{"Grid"},
			Functions: []string{"operator[]"},
		},
		{
			Name: "decay copy with auto(x) (23)",
			Code: `namespace report {

int copy(int value) {
    return auto(value);
}

}`,
			Functions: []string{"copy"},
		},
		{
			Name: "if consteval (23)",
			Code: `namespace report {

int clamp(int value) {
    if consteval {
        return value;
    } else {
        return value < 0 ? 0 : value;
    }
}

}`,
			Gap: "tree-sitter-cpp 0.23.4 reads consteval on a function, but not as the condition of an if",
		},
		{
			Name: "pack indexing (26)",
			Code: `namespace report {

template <typename... Ts>
struct Head {
    using type = Ts...[0];
};

}`,
			Gap: "tree-sitter-cpp 0.23.4 reads no index on a template parameter pack",
		},
		{
			Name: "deleted function with a reason (26)",
			Code: `namespace report {

struct Handle {
    Handle() = default;
    Handle(const Handle&) = delete("a handle is moved, never copied");
};

}`,
			Gap: "tree-sitter-cpp 0.23.4 reads = delete, but not the reason that follows it",
		},
	})
}
