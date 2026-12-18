package treesitter

import (
	"encoding/binary"
	"errors"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"google.golang.org/protobuf/proto"
)

// The visitor indexes the same declarations in two places: the file tree
// owns them and namespaces list them in source order. Protobuf alone would
// duplicate whole subtrees, losing pointer identity during metric visits.
// Store each namespace list as indices into the file tree instead.
type declarations struct {
	classes    []*pb.StmtClass
	functions  []*pb.StmtFunction
	namespaces []*pb.Stmts
}

func (d *declarations) collect(s *pb.Stmts) {
	if s == nil {
		return
	}
	for _, c := range s.StmtClass {
		d.classes = append(d.classes, c)
		d.collect(c.GetStmts())
	}
	for _, f := range s.StmtFunction {
		d.functions = append(d.functions, f)
		d.collect(f.GetStmts())
	}
	d.collectNamespaces(s)
}

func (d *declarations) collectNamespaces(s *pb.Stmts) {
	for _, ns := range s.GetStmtNamespace() {
		if body := ns.GetStmts(); body != nil {
			d.namespaces = append(d.namespaces, body)
			d.collectNamespaces(body)
		}
	}
}

func indices[T comparable](nodes []T) map[T]int {
	out := make(map[T]int, len(nodes))
	for i, n := range nodes {
		out[n] = i
	}
	return out
}

// A namespace stores a count followed by zero-based declaration indices.
// Repeated references are valid. An unknown declaration makes this file
// ineligible for caching because its identity could not be restored.
func appendRefs[T comparable](dst []byte, refs []T, index map[T]int) ([]byte, error) {
	dst = binary.AppendUvarint(dst, uint64(len(refs)))
	for _, ref := range refs {
		i, ok := index[ref]
		if !ok {
			return nil, errors.New("declaration outside file tree")
		}
		dst = binary.AppendUvarint(dst, uint64(i))
	}
	return dst, nil
}

func marshalTree(file *pb.File) ([]byte, error) {
	var d declarations
	d.collect(file.Stmts)
	// Files without namespace aliases need only the zero-length header.
	if len(d.namespaces) == 0 {
		return proto.MarshalOptions{}.MarshalAppend([]byte{0}, file)
	}
	classes, functions := indices(d.classes), indices(d.functions)
	var refs []byte
	for _, ns := range d.namespaces {
		var err error
		refs, err = appendRefs(refs, ns.StmtClass, classes)
		if err != nil {
			return nil, err
		}
		refs, err = appendRefs(refs, ns.StmtFunction, functions)
		if err != nil {
			return nil, err
		}
		cs, fs := ns.StmtClass, ns.StmtFunction
		ns.StmtClass, ns.StmtFunction = nil, nil
		defer func() { ns.StmtClass, ns.StmtFunction = cs, fs }()
	}
	data := binary.AppendUvarint(nil, uint64(len(refs)))
	return proto.MarshalOptions{}.MarshalAppend(append(data, refs...), file)
}

func readRefs[T any](refs *[]byte, nodes []T) ([]T, bool) {
	count, n := binary.Uvarint(*refs)
	if n <= 0 || count > uint64(len(*refs)-n) {
		return nil, false
	}
	*refs = (*refs)[n:]
	if count == 0 {
		return nil, true
	}
	out := make([]T, count)
	for pos := range out {
		i, n := binary.Uvarint(*refs)
		if n <= 0 || i >= uint64(len(nodes)) {
			return nil, false
		}
		*refs = (*refs)[n:]
		out[pos] = nodes[i]
	}
	return out, true
}

func unmarshalTree(data []byte, file *pb.File) bool {
	size, n := binary.Uvarint(data)
	if n <= 0 || size > uint64(len(data)-n) {
		return false
	}
	end := n + int(size)
	if proto.Unmarshal(data[end:], file) != nil || file.Stmts == nil {
		return false
	}
	refs := data[n:end]
	var d declarations
	d.collect(file.Stmts)
	for _, ns := range d.namespaces {
		var ok bool
		if ns.StmtClass, ok = readRefs(&refs, d.classes); !ok {
			return false
		}
		if ns.StmtFunction, ok = readRefs(&refs, d.functions); !ok {
			return false
		}
	}
	return len(refs) == 0
}
