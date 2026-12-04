package launch

/*
#cgo pkg-config: sqlite3 yaml-0.1
#include <sqlite3.h>
#include <yaml.h>
#include <stdlib.h>
#include <time.h>
static int bind_text(sqlite3_stmt *s,int n,const char *p){return sqlite3_bind_text(s,n,p,-1,SQLITE_TRANSIENT);}
static long long millis(int id){struct timespec t; if(clock_gettime(id,&t))return 0;return (long long)t.tv_sec*1000+t.tv_nsec/1000000;}
static yaml_node_t *node(yaml_document_t *d,int n){return yaml_document_get_node(d,n);}
static int pairs(yaml_node_t *n){return n->data.mapping.pairs.top-n->data.mapping.pairs.start;}
static int key(yaml_node_t *n,int i){return n->data.mapping.pairs.start[i].key;}
static int val(yaml_node_t *n,int i){return n->data.mapping.pairs.start[i].value;}
static int items(yaml_node_t *n){return n->data.sequence.items.top-n->data.sequence.items.start;}
static int item(yaml_node_t *n,int i){return n->data.sequence.items.start[i];}
static char *scalar(yaml_node_t *n){return (char*)n->data.scalar.value;}
static int plain(yaml_node_t *n){return n->data.scalar.style==YAML_PLAIN_SCALAR_STYLE;}
*/
import "C"
import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"unsafe"
)

type database struct{ db *C.sqlite3 }

func openDB(path string, readonly bool) (*database, error) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	var db *C.sqlite3
	flags := C.int(C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_CREATE)
	if readonly {
		flags = C.SQLITE_OPEN_READONLY
	}
	if C.sqlite3_open_v2(p, &db, flags, nil) != C.SQLITE_OK {
		e := fmt.Errorf("sqlite: %s", C.GoString(C.sqlite3_errmsg(db)))
		C.sqlite3_close(db)
		return nil, e
	}
	C.sqlite3_busy_timeout(db, 2000)
	return &database{db}, nil
}
func (d *database) close() { C.sqlite3_close(d.db) }
func (d *database) query(sql string, args ...any) ([][]string, error) {
	q := C.CString(sql)
	defer C.free(unsafe.Pointer(q))
	var s *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(d.db, q, -1, &s, nil) != C.SQLITE_OK {
		return nil, fmt.Errorf("sqlite: %s", C.GoString(C.sqlite3_errmsg(d.db)))
	}
	defer C.sqlite3_finalize(s)
	for i, a := range args {
		switch v := a.(type) {
		case int:
			C.sqlite3_bind_int64(s, C.int(i+1), C.sqlite3_int64(v))
		case int64:
			C.sqlite3_bind_int64(s, C.int(i+1), C.sqlite3_int64(v))
		case bool:
			n := 0
			if v {
				n = 1
			}
			C.sqlite3_bind_int(s, C.int(i+1), C.int(n))
		default:
			p := C.CString(fmt.Sprint(v))
			C.bind_text(s, C.int(i+1), p)
			C.free(unsafe.Pointer(p))
		}
	}
	var rows [][]string
	for {
		r := C.sqlite3_step(s)
		if r == C.SQLITE_DONE {
			return rows, nil
		}
		if r != C.SQLITE_ROW {
			return nil, fmt.Errorf("sqlite: %s", C.GoString(C.sqlite3_errmsg(d.db)))
		}
		row := make([]string, int(C.sqlite3_column_count(s)))
		for i := range row {
			p := C.sqlite3_column_text(s, C.int(i))
			if p != nil {
				row[i] = C.GoString((*C.char)(unsafe.Pointer(p)))
			}
		}
		rows = append(rows, row)
	}
}
func (d *database) exec(sql string, args ...any) error { _, e := d.query(sql, args...); return e }
func (d *database) changes() int                       { return int(C.sqlite3_changes(d.db)) }
func readYAML(path string) (map[string]any, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	p := (*C.yaml_parser_t)(C.calloc(1, C.sizeof_yaml_parser_t))
	d := (*C.yaml_document_t)(C.calloc(1, C.sizeof_yaml_document_t))
	if p == nil || d == nil {
		C.free(unsafe.Pointer(p))
		C.free(unsafe.Pointer(d))
		return nil, fmt.Errorf("YAML allocation failed")
	}
	defer C.free(unsafe.Pointer(p))
	defer C.free(unsafe.Pointer(d))
	if C.yaml_parser_initialize(p) == 0 {
		return nil, fmt.Errorf("YAML parser allocation failed")
	}
	defer C.yaml_parser_delete(p)
	data := C.CBytes(b)
	defer C.free(data)
	C.yaml_parser_set_input_string(p, (*C.uchar)(data), C.size_t(len(b)))
	if C.yaml_parser_load(p, d) == 0 {
		return nil, fmt.Errorf("YAML %s: %s", path, C.GoString(p.problem))
	}
	defer C.yaml_document_delete(d)
	var decode func(*C.yaml_node_t, int) (any, error)
	decode = func(n *C.yaml_node_t, depth int) (any, error) {
		if n == nil {
			return nil, nil
		}
		if depth > 100 {
			return nil, fmt.Errorf("YAML recursive/deep alias")
		}
		switch n._type {
		case C.YAML_MAPPING_NODE:
			m := map[string]any{}
			for i := 0; i < int(C.pairs(n)); i++ {
				k := C.node(d, C.key(n, C.int(i)))
				v, e := decode(C.node(d, C.val(n, C.int(i))), depth+1)
				if e != nil {
					return nil, e
				}
				if k != nil && k._type == C.YAML_SCALAR_NODE {
					m[C.GoString(C.scalar(k))] = v
				}
			}
			return m, nil
		case C.YAML_SEQUENCE_NODE:
			a := []any{}
			for i := 0; i < int(C.items(n)); i++ {
				v, e := decode(C.node(d, C.item(n, C.int(i))), depth+1)
				if e != nil {
					return nil, e
				}
				a = append(a, v)
			}
			return a, nil
		default:
			s := C.GoString(C.scalar(n))
			if C.plain(n) != 0 {
				switch strings.ToLower(s) {
				case "null", "~", "":
					return nil, nil
				case "true":
					return true, nil
				case "false":
					return false, nil
				}
				if v, e := strconv.ParseInt(s, 10, 64); e == nil {
					return v, nil
				}
				if strings.ContainsAny(s, ".eE") {
					if v, e := strconv.ParseFloat(s, 64); e == nil {
						return v, nil
					}
				}
			}
			return s, nil
		}
	}
	v, e := decode(C.yaml_document_get_root_node(d), 0)
	if e != nil {
		return nil, e
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("YAML 配置应为映射")
	}
	return m, nil
}
func clockStamp() Stamp {
	return Stamp{UTC: now(), Mono: int64(C.millis(C.CLOCK_MONOTONIC)), Boot: int64(C.millis(C.CLOCK_BOOTTIME))}
}
