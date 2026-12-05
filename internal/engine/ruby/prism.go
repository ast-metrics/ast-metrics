package ruby

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// prismScript asks Ruby's Prism parser for one file and prints a compact JSON
// tree. Prism is the parser Ruby 3.4 and newer ship with, so the syntax this
// engine accepts is the syntax of the Ruby that runs the script.
const prismScript = `
require "prism"
require "json"

major, minor = RUBY_VERSION.split(".").map(&:to_i)
if major < 3 || (major == 3 && minor < 4)
  warn "ruby #{RUBY_VERSION} is older than 3.4"
  exit 2
end

def callish?(node)
  type = node.type
  type == :call_node || type == :call_operator_write_node || type == :call_and_write_node || type == :call_or_write_node
end

def source_slice(source, loc)
  return nil if loc.nil?
  source.byteslice(loc.start_offset, loc.end_offset - loc.start_offset)
end

def emit(node, source)
  return nil unless node.is_a?(Prism::Node)
  loc = node.location
  out = {
    "t" => node.type.to_s,
    "sl" => loc.start_line,
    "el" => loc.end_line,
    "sb" => loc.start_offset,
    "eb" => loc.end_offset,
  }
  out["ifkw"] = !node.if_keyword_loc.nil? if node.respond_to?(:if_keyword_loc)
  # call_operator_loc is "." or "&.". Parentheses are opening_loc equal to
  # "("; an index call's opening_loc is "[" and is not a call operator.
  if callish?(node)
    op_loc = node.respond_to?(:call_operator_loc) ? node.call_operator_loc : nil
    if (slice = source_slice(source, op_loc)) && !slice.empty?
      out["call_op"] = utf8_string(slice)
    end
    if node.respond_to?(:opening_loc) && source_slice(source, node.opening_loc) == "("
      out["paren"] = true
    end
  end
  node.deconstruct_keys(nil).each do |key, value|
    name = key.to_s
    next if name == "location" || name.end_with?("_loc") || name == "node_id" || name == "locals" || name == "depth"
    encoded = emit_value(value, source)
    out[name] = encoded unless encoded.nil?
  end
  # deconstruct_keys omits operator on and/or and on assignments. The source
  # slice is the token as written: "+=" rather than the symbol :+.
  if (text = recorded_operator(node, source))
    out["operator"] = text
    out.delete("binary_operator")
  end
  out
end

def operator_node?(node)
  type = node.type.to_s
  type == "and_node" || type == "or_node" || type.end_with?("write_node")
end

def recorded_operator(node, source)
  return nil unless operator_node?(node)
  return nil unless node.respond_to?(:operator) && !node.operator.nil?
  if node.respond_to?(:operator_loc)
    slice = source_slice(source, node.operator_loc)
    return utf8_string(slice) if slice && !slice.empty?
  end
  utf8_string(node.operator.to_s)
end

def emit_value(value, source)
  case value
  when nil
    nil
  when Prism::Node
    emit(value, source)
  when Array
    items = value.filter_map { |item| emit_value(item, source) }
    items.empty? ? nil : items
  when Symbol
    value.to_s
  when String
    utf8_string(value)
  when Integer, TrueClass, FalseClass
    value
  else
    nil
  end
end

# Prism string nodes keep the raw bytes. A literal such as "\x1F\x8B" is
# ASCII-8BIT, and JSON.generate refuses to emit it.
def utf8_string(value)
  text = value.to_s
  return text if text.encoding == Encoding::UTF_8 && text.valid_encoding?
  text.encode(Encoding::UTF_8, invalid: :replace, undef: :replace)
end

path = ARGV.fetch(0)
source = File.binread(path)
result = Prism.parse_file(path)
payload = {
  "tree" => emit(result.value, source),
  "errors" => result.errors.map { |err| utf8_string("#{err.message} at #{err.location.start_line}") },
}
puts JSON.generate(payload)
`

type rubyTool struct {
	path    string
	version string
	err     error
}

var (
	rubyOnce sync.Once
	rubyBin  rubyTool
)

// rubyToolAtLeast34 finds a Ruby 3.4 or newer on PATH. Prism is part of that
// Ruby, so a separate parser binary is not required.
func rubyToolAtLeast34() rubyTool {
	rubyOnce.Do(func() {
		path, err := exec.LookPath("ruby")
		if err != nil {
			rubyBin = rubyTool{err: fmt.Errorf("ruby 3.4 or newer is required to parse Ruby (Prism): %w", err)}
			return
		}
		out, err := exec.Command(path, "-e", "print RUBY_VERSION").Output()
		if err != nil {
			rubyBin = rubyTool{err: fmt.Errorf("ruby 3.4 or newer is required to parse Ruby (Prism): %w", err)}
			return
		}
		version := strings.TrimSpace(string(out))
		if !rubyAtLeast(version, 3, 4) {
			rubyBin = rubyTool{err: fmt.Errorf("ruby %s is older than 3.4; Prism support needs Ruby 3.4 or newer", version)}
			return
		}
		rubyBin = rubyTool{path: path, version: version}
	})
	return rubyBin
}

func rubyAtLeast(version string, major, minor int) bool {
	parts := strings.Split(version, ".")
	if len(parts) == 0 {
		return false
	}
	gotMajor, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	gotMinor := 0
	if len(parts) > 1 {
		gotMinor, err = strconv.Atoi(parts[1])
		if err != nil {
			return false
		}
	}
	if gotMajor != major {
		return gotMajor > major
	}
	return gotMinor >= minor
}

type prismResult struct {
	Tree   *pnode   `json:"tree"`
	Errors []string `json:"errors"`
}

func parsePrism(path string) (*prismResult, error) {
	tool := rubyToolAtLeast34()
	if tool.err != nil {
		return nil, tool.err
	}
	cmd := exec.Command(tool.path, "-rprism", "-e", prismScript, "--", path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("prism: %s", message)
	}
	var result prismResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return nil, fmt.Errorf("prism: cannot read the syntax tree: %w", err)
	}
	linkParents(result.Tree, nil)
	return &result, nil
}

// pnode is one Prism node. Scalar fields live in scalar, child nodes in kids.
type pnode struct {
	T         string
	SL        int
	EL        int
	SB        int
	EB        int
	Name      string
	Op        string
	Unescaped string
	Ifkw      bool
	CallOp    string
	Paren     bool
	scalar    map[string]string
	kids      map[string][]*pnode
	parent    *pnode
}

func (n *pnode) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	n.scalar = map[string]string{}
	n.kids = map[string][]*pnode{}
	for key, value := range raw {
		value = bytes.TrimSpace(value)
		switch key {
		case "t":
			if err := json.Unmarshal(value, &n.T); err != nil {
				return err
			}
			continue
		case "sl":
			n.SL = jsonInt(value)
			continue
		case "el":
			n.EL = jsonInt(value)
			continue
		case "sb":
			n.SB = jsonInt(value)
			continue
		case "eb":
			n.EB = jsonInt(value)
			continue
		case "ifkw":
			_ = json.Unmarshal(value, &n.Ifkw)
			continue
		case "call_op":
			if err := json.Unmarshal(value, &n.CallOp); err != nil {
				return err
			}
			continue
		case "paren":
			if err := json.Unmarshal(value, &n.Paren); err != nil {
				return err
			}
			continue
		}
		if len(value) == 0 {
			continue
		}
		switch value[0] {
		case '{':
			child := &pnode{}
			if err := child.UnmarshalJSON(value); err != nil {
				return err
			}
			n.kids[key] = []*pnode{child}
		case '[':
			var elems []json.RawMessage
			if err := json.Unmarshal(value, &elems); err != nil {
				return err
			}
			var children []*pnode
			for _, elem := range elems {
				elem = bytes.TrimSpace(elem)
				if len(elem) == 0 || elem[0] != '{' {
					continue
				}
				child := &pnode{}
				if err := child.UnmarshalJSON(elem); err != nil {
					return err
				}
				children = append(children, child)
			}
			if len(children) > 0 {
				n.kids[key] = children
			}
		default:
			text := jsonScalar(value)
			n.scalar[key] = text
			switch key {
			case "name":
				n.Name = text
			case "operator", "binary_operator":
				n.Op = text
			case "unescaped":
				n.Unescaped = text
			}
		}
	}
	return nil
}

func jsonInt(raw json.RawMessage) int {
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		return number
	}
	return 0
}

func jsonScalar(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err == nil {
		return number.String()
	}
	var flag bool
	if err := json.Unmarshal(raw, &flag); err == nil {
		if flag {
			return "true"
		}
		return "false"
	}
	return strings.Trim(string(raw), `"`)
}

func (n *pnode) list(key string) []*pnode {
	if n == nil {
		return nil
	}
	return n.kids[key]
}

func (n *pnode) one(key string) *pnode {
	kids := n.list(key)
	if len(kids) == 0 {
		return nil
	}
	return kids[0]
}

func linkParents(n, parent *pnode) {
	if n == nil {
		return
	}
	n.parent = parent
	for _, kids := range n.kids {
		for _, child := range kids {
			linkParents(child, n)
		}
	}
}
