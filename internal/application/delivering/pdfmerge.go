package delivering

import (
	"bytes"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
)

// A minimal PDF joiner for what Chromium prints: a classic cross-reference table, no object
// streams. It copies every object that the pages reach and writes a new page tree. Anything else
// is refused, and the caller then keeps separate files.

// PDFError is a file this joiner does not understand.
type PDFError struct{ Reason string }

// Error implements error.
func (e *PDFError) Error() string { return "pdf: " + e.Reason }

var (
	startXref = regexp.MustCompile(`startxref\s+(\d+)\s+%%EOF\s*$`)
	// token finds, in the order they appear, a string, a comment, a hex string or a reference.
	pdfToken  = regexp.MustCompile(`\((?:\\.|[^\\()])*\)|<<|<[0-9A-Fa-f\s]*>|%[^\n]*|\b(\d+)\s+0\s+R\b`)
	rootRef   = regexp.MustCompile(`/Root\s+(\d+)\s+0\s+R`)
	pagesRef  = regexp.MustCompile(`/Pages\s+(\d+)\s+0\s+R`)
	kidsList  = regexp.MustCompile(`/Kids\s*\[([^\]]*)\]`)
	reference = regexp.MustCompile(`(\d+)\s+0\s+R`)
	parentRef = regexp.MustCompile(`/Parent\s+\d+\s+0\s+R`)
	pageType  = regexp.MustCompile(`/Type\s*/Page\b`)
)

// PDFFile is the objects of one file, each without its "n 0 obj" and "endobj".
type PDFFile struct {
	objects map[int][]byte
	root    int
}

func readPDF(data []byte) (*PDFFile, error) {
	found := startXref.FindSubmatch(data[max(len(data)-64, 0):])
	if found == nil {
		return nil, &PDFError{"no startxref"}
	}
	at, _ := strconv.Atoi(string(found[1]))
	if at >= len(data) || !bytes.HasPrefix(data[at:], []byte("xref")) {
		return nil, &PDFError{"no classic cross-reference table"}
	}
	table, trailer, ok := bytes.Cut(data[at:], []byte("trailer"))
	root := rootRef.FindSubmatch(trailer)
	if !ok || root == nil {
		return nil, &PDFError{"no trailer"}
	}
	offsets, err := readXref(table)
	if err != nil {
		return nil, err
	}
	f := &PDFFile{objects: map[int][]byte{}}
	f.root, _ = strconv.Atoi(string(root[1]))
	return f, f.cut(data, offsets, at)
}

// readXref maps object numbers to their offsets.
func readXref(table []byte) (map[int]int, error) {
	fields := bytes.Fields(table)[1:]
	offsets := map[int]int{}
	for len(fields) >= 2 {
		first, _ := strconv.Atoi(string(fields[0]))
		count, _ := strconv.Atoi(string(fields[1]))
		fields = fields[2:]
		if count*3 > len(fields) {
			return nil, &PDFError{"short cross-reference table"}
		}
		for i := range count {
			if string(fields[3*i+2]) == "n" {
				offsets[first+i], _ = strconv.Atoi(string(fields[3*i]))
			}
		}
		fields = fields[count*3:]
	}
	return offsets, nil
}

// cut takes the body of every object: each ends where the next one starts.
func (f *PDFFile) cut(data []byte, offsets map[int]int, end int) error {
	starts := slices.Sorted(maps.Values(offsets))
	starts = append(starts, end)
	for number, offset := range offsets {
		at, _ := slices.BinarySearch(starts, offset)
		if offset >= len(data) || at+1 >= len(starts) || starts[at+1] > len(data) {
			return &PDFError{"an offset points outside the file"}
		}
		body := data[offset:starts[at+1]]
		_, body, ok := bytes.Cut(body, []byte(" obj"))
		last := bytes.LastIndex(body, []byte("endobj"))
		if !ok || last < 0 {
			return &PDFError{fmt.Sprintf("object %d is not an object", number)}
		}
		f.objects[number] = bytes.TrimSpace(body[:last])
	}
	return nil
}

// dictionary is the part of an object before its stream, which holds its references.
func dictionary(body []byte) (head, stream []byte) {
	if at := bytes.Index(body, []byte("stream")); at >= 0 {
		return body[:at], body[at:]
	}
	return body, nil
}

// pages lists the page objects in order.
func (f *PDFFile) pages() ([]int, error) {
	found := pagesRef.FindSubmatch(f.objects[f.root])
	if found == nil {
		return nil, &PDFError{"no page tree"}
	}
	number, _ := strconv.Atoi(string(found[1]))
	return f.leaves(number, 0)
}

func (f *PDFFile) leaves(number, depth int) ([]int, error) {
	body := f.objects[number]
	if pageType.Match(body) {
		return []int{number}, nil
	}
	kids := kidsList.FindSubmatch(body)
	if kids == nil || depth > 16 {
		return nil, &PDFError{"a page tree without pages"}
	}
	var pages []int
	for _, ref := range reference.FindAllSubmatch(kids[1], -1) {
		child, _ := strconv.Atoi(string(ref[1]))
		below, err := f.leaves(child, depth+1)
		if err != nil {
			return nil, err
		}
		pages = append(pages, below...)
	}
	return pages, nil
}

// references lists what a body refers to.
func references(body []byte) []int {
	head, _ := dictionary(body)
	var found []int
	for _, m := range pdfToken.FindAllSubmatch(head, -1) {
		if m[1] != nil {
			n, _ := strconv.Atoi(string(m[1]))
			found = append(found, n)
		}
	}
	return found
}

// Merger writes the objects of several files under new numbers.
type Merger struct {
	objects [][]byte
	kids    []string
}

// pagesNumber is the object of the new page tree; the catalog is 1.
const pagesNumber = 2

// add copies the pages of a file with everything they reach.
func (m *Merger) add(f *PDFFile) error {
	pages, err := f.pages()
	if err != nil {
		return err
	}
	numbers := map[int]int{}
	var queue []int
	give := func(old int) int {
		if _, ok := numbers[old]; !ok {
			numbers[old] = len(m.objects) + pagesNumber + len(queue) + 1
			queue = append(queue, old)
		}
		return numbers[old]
	}
	for _, page := range pages {
		f.objects[page] = parentRef.ReplaceAll(f.objects[page], nil)
		m.kids = append(m.kids, strconv.Itoa(give(page))+" 0 R")
	}
	for i := 0; i < len(queue); i++ {
		body, ok := f.objects[queue[i]]
		if !ok {
			return &PDFError{"a reference to a missing object"}
		}
		for _, ref := range references(body) {
			give(ref)
		}
	}
	for _, old := range queue {
		m.objects = append(m.objects, renumber(f.objects[old], numbers, slices.Contains(pages, old)))
	}
	return nil
}

func renumber(body []byte, numbers map[int]int, isPage bool) []byte {
	head, stream := dictionary(body)
	head = pdfToken.ReplaceAllFunc(head, func(found []byte) []byte {
		m := pdfToken.FindSubmatch(found)
		if m[1] == nil {
			return found
		}
		old, _ := strconv.Atoi(string(m[1]))
		return []byte(strconv.Itoa(numbers[old]) + " 0 R")
	})
	if isPage {
		head = bytes.Replace(head, []byte("<<"), []byte(fmt.Sprintf("<</Parent %d 0 R", pagesNumber)), 1)
	}
	return append(slices.Clone(head), stream...)
}

func (m *Merger) write() []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xd3\xeb\xe9\xe1\n")
	all := append([][]byte{
		[]byte(fmt.Sprintf("<</Type/Catalog/Pages %d 0 R>>", pagesNumber)),
		[]byte(fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]>>", len(m.kids), bytes.Join(asBytes(m.kids), []byte(" ")))),
	}, m.objects...)
	offsets := make([]int, len(all))
	for i, body := range all {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	at := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(all)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(all)+1, at)
	return out.Bytes()
}

func asBytes(texts []string) [][]byte {
	out := make([][]byte, len(texts))
	for i, text := range texts {
		out[i] = []byte(text)
	}
	return out
}

// mergePDF joins the pages of several PDF files into one.
func mergePDF(files [][]byte) ([]byte, error) {
	m := &Merger{}
	for _, data := range files {
		f, err := readPDF(data)
		if err != nil {
			return nil, err
		}
		if err := m.add(f); err != nil {
			return nil, err
		}
	}
	return m.write(), nil
}
