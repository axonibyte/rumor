package report

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// outlineNode is one bookmark of a PDF and the bookmarks under it.
type outlineNode struct {
	Title string
	Kids  []outlineNode
}

var (
	pdfObject   = regexp.MustCompile(`(?s)(\d+) 0 obj(.*?)endobj`)
	pdfCatalog  = regexp.MustCompile(`/Type\s*/Catalog\b`)
	pdfOutlines = regexp.MustCompile(`/Outlines\s+(\d+) 0 R`)
	pdfFirst    = regexp.MustCompile(`/First\s+(\d+) 0 R`)
	pdfNext     = regexp.MustCompile(`/Next\s+(\d+) 0 R`)
)

// readOutline is the arms' reader of a PDF's bookmarks, written here against
// the PDF format and not against what the template emits (R12 d5). It walks
// the catalog's /Outlines by /First and /Next. It answers present=false when
// the catalog names NO /Outlines, and present=true with no nodes when it names
// one holding none -- two different failures a single empty answer would fold
// together (quill, coop r12.5/5 THREE; fable's condition 4 at r12.5/10).
//
// WHAT IT DOES NOT READ: object streams and compressed cross-reference data.
// Skia writes outline objects plainly; a PDF that packed them into an
// /ObjStm is refused by name rather than read as having no outline.
func readOutline(pdf []byte) (present bool, roots []outlineNode, err error) {
	objs := map[string]string{}
	catalog := ""
	for _, m := range pdfObject.FindAllSubmatch(pdf, -1) {
		body := string(m[2])
		objs[string(m[1])] = body
		if pdfCatalog.MatchString(body) {
			catalog = body
		}
	}
	if catalog == "" {
		if strings.Contains(string(pdf), "/ObjStm") {
			return false, nil, fmt.Errorf("the catalog is inside an object stream, which this reader does not read")
		}
		return false, nil, fmt.Errorf("the PDF has no readable catalog")
	}
	om := pdfOutlines.FindStringSubmatch(catalog)
	if om == nil {
		return false, nil, nil
	}
	root, ok := objs[om[1]]
	if !ok {
		return true, nil, fmt.Errorf("the catalog names outline object %s, which the PDF does not hold", om[1])
	}
	seen := map[string]bool{}
	var walk func(first string) ([]outlineNode, error)
	walk = func(first string) ([]outlineNode, error) {
		var out []outlineNode
		for id := first; id != ""; {
			if seen[id] {
				return nil, fmt.Errorf("outline object %s is reached twice", id)
			}
			seen[id] = true
			body, ok := objs[id]
			if !ok {
				return nil, fmt.Errorf("outline object %s is not in the PDF", id)
			}
			title, err := pdfTitle(body)
			if err != nil {
				return nil, fmt.Errorf("outline object %s: %w", id, err)
			}
			n := outlineNode{Title: title}
			if f := pdfFirst.FindStringSubmatch(body); f != nil {
				if n.Kids, err = walk(f[1]); err != nil {
					return nil, err
				}
			}
			out = append(out, n)
			id = ""
			if nx := pdfNext.FindStringSubmatch(body); nx != nil {
				id = nx[1]
			}
		}
		return out, nil
	}
	f := pdfFirst.FindStringSubmatch(root)
	if f == nil {
		return true, []outlineNode{}, nil
	}
	roots, err = walk(f[1])
	return true, roots, err
}

// pdfTitle reads an outline item's /Title: a literal string with its escapes,
// or a hex string, UTF-16BE behind a byte-order mark when it carries one.
func pdfTitle(body string) (string, error) {
	i := strings.Index(body, "/Title")
	if i < 0 {
		return "", fmt.Errorf("no /Title")
	}
	s := strings.TrimLeft(body[i+len("/Title"):], " \r\n\t")
	switch {
	case strings.HasPrefix(s, "("):
		var b strings.Builder
		depth := 0
		for j := 0; j < len(s); j++ {
			c := s[j]
			switch {
			case c == '\\' && j+1 < len(s):
				j++
				switch e := s[j]; e {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case 'b':
					b.WriteByte('\b')
				case 'f':
					b.WriteByte('\f')
				case '0', '1', '2', '3', '4', '5', '6', '7':
					k := j
					for k < len(s) && k < j+3 && s[k] >= '0' && s[k] <= '7' {
						k++
					}
					v, _ := strconv.ParseUint(s[j:k], 8, 8)
					b.WriteByte(byte(v))
					j = k - 1
				default:
					b.WriteByte(e)
				}
			case c == '(':
				if depth > 0 {
					b.WriteByte(c)
				}
				depth++
			case c == ')':
				depth--
				if depth == 0 {
					return decodePDFText([]byte(b.String())), nil
				}
				b.WriteByte(c)
			default:
				b.WriteByte(c)
			}
		}
		return "", fmt.Errorf("an unterminated /Title")
	case strings.HasPrefix(s, "<"):
		end := strings.IndexByte(s, '>')
		if end < 0 {
			return "", fmt.Errorf("an unterminated hex /Title")
		}
		hex := strings.Join(strings.Fields(s[1:end]), "")
		if len(hex)%2 == 1 {
			hex += "0"
		}
		raw := make([]byte, len(hex)/2)
		for k := range raw {
			v, err := strconv.ParseUint(hex[2*k:2*k+2], 16, 8)
			if err != nil {
				return "", fmt.Errorf("a hex /Title that is not hex: %w", err)
			}
			raw[k] = byte(v)
		}
		return decodePDFText(raw), nil
	}
	return "", fmt.Errorf("a /Title that is neither a literal nor a hex string")
}

func decodePDFText(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		u := make([]uint16, 0, (len(raw)-2)/2)
		for k := 2; k+1 < len(raw); k += 2 {
			u = append(u, uint16(raw[k])<<8|uint16(raw[k+1]))
		}
		return string(utf16.Decode(u))
	}
	return string(raw)
}

// THE READER IS SELF-TESTED ON PDFS WRITTEN HERE, one per answer it can give:
// no /Outlines; /Outlines holding no item; a tree with a nested level, an
// escaped literal and a UTF-16 hex title; and a cycle, refused rather than
// looped. The absent and the empty answers are each driven, so neither can
// stand in for the other.
func TestTheOutlineReaderAnswersEachShape(t *testing.T) {
	const catalogNone = "1 0 obj <</Type /Catalog /Pages 2 0 R>> endobj"
	const catalogSome = "1 0 obj <</Type /Catalog /Pages 2 0 R /Outlines 5 0 R>> endobj"

	present, roots, err := readOutline([]byte(catalogNone))
	if err != nil || present || roots != nil {
		t.Errorf("no /Outlines read as present=%v %v %v", present, roots, err)
	}

	present, roots, err = readOutline([]byte(catalogSome + "\n5 0 obj <</Type /Outlines /Count 0>> endobj"))
	if err != nil || !present || roots == nil || len(roots) != 0 {
		t.Errorf("an empty /Outlines read as present=%v %#v %v", present, roots, err)
	}

	tree := catalogSome + `
5 0 obj <</Type /Outlines /First 6 0 R /Last 8 0 R /Count 3>> endobj
6 0 obj <</Title (Findings \(two\)) /Parent 5 0 R /First 7 0 R /Last 7 0 R /Next 8 0 R>> endobj
7 0 obj <</Title (cap -- alice at position 4) /Parent 6 0 R>> endobj
8 0 obj <</Title <FEFF00410063007400 6F0072> /Parent 5 0 R /Prev 6 0 R>> endobj`
	present, roots, err = readOutline([]byte(tree))
	want := []outlineNode{
		{Title: "Findings (two)", Kids: []outlineNode{{Title: "cap -- alice at position 4"}}},
		{Title: "Actor"},
	}
	if err != nil || !present || !reflect.DeepEqual(roots, want) {
		t.Errorf("the tree read as present=%v %#v %v, want %#v", present, roots, err, want)
	}

	cycle := catalogSome + `
5 0 obj <</Type /Outlines /First 6 0 R>> endobj
6 0 obj <</Title (a) /Next 6 0 R>> endobj`
	if _, _, err := readOutline([]byte(cycle)); err == nil || !strings.Contains(err.Error(), "reached twice") {
		t.Errorf("a cyclic outline read without refusal: %v", err)
	}
}
