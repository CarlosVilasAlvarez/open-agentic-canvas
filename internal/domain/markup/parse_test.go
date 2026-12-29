package markup_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

func parse(t *testing.T, source string) *markup.Document {
	t.Helper()
	d, err := markup.Parse("boards/a.html", source)
	if err != nil {
		t.Fatalf("Parse(%q): %v", source, err)
	}
	return d
}

func find(t *testing.T, d *markup.Document, tag string) *markup.Node {
	t.Helper()
	for n := range d.Elements() {
		if n.Tag == tag {
			return n
		}
	}
	t.Fatalf("no <%s>", tag)
	return nil
}

func TestParse_rejectsWhatBrowsersWouldReadDifferently(t *testing.T) {
	tests := []struct{ name, source, code, message string }{
		{"never closed", "<main>\n  <div>", "markup.unclosed", "boards/a.html:2:3: <div> is never closed: found the end of the file instead"},
		{"closed by an ancestor", "<main><div></main>", "markup.unclosed", "1:7: <div> is never closed: found </main> at 1:12"},
		{"closes nothing", "<p></p></div>", "markup.unexpected_close", "1:8: </div> closes nothing"},
		{"close of a void", "</br>", "markup.unexpected_close", "has no close tag"},
		{"unquoted", `<a href=x>y</a>`, "markup.unquoted_attribute", `Write href="..."`},
		{"duplicate", `<a id="1" ID="2"></a>`, "markup.duplicate_attribute", "twice"},
		{"uppercase", "<Div></Div>", "markup.uppercase_tag", "Write <div>"},
		{"uppercase close", "<div></DIV>", "markup.uppercase_tag", "Write </div>"},
		{"doctype", "<!DOCTYPE html><p></p>", "markup.document", "send only the content"},
		{"body", "<body></body>", "markup.document", "fragment"},
		{"uppercase html", "<HTML></HTML>", "markup.document", "fragment"},
		{"self closed", "<div />", "markup.self_closed", "<div></div>"},
		{"self closed custom", `<c-button label="a"/>`, "markup.self_closed", "</c-button>"},
		{"self closed in foreignObject", "<svg><foreignObject><div/></foreignObject></svg>", "markup.self_closed", "div"},
		{"div in p", "<p><span><div></div></span></p>", "markup.nesting", "<p> cannot contain <div>: browsers close the <p> first"},
		{"p in p", "<p><p></p></p>", "markup.nesting", "cannot contain <p>"},
		{"a in a", "<a><span><a></a></span></a>", "markup.nesting", "<a> cannot contain <a>"},
		{"button in button", "<button><button></button></button>", "markup.nesting", "<button>"},
		{"form in form", "<form><form></form></form>", "markup.nesting", "<form>"},
		{"tr in table", "<table><tr></tr></table>", "markup.nesting", "<tbody>"},
		{"stray at end", "a <", "markup.syntax", "stray <"},
		{"stray", "a <= b", "markup.syntax", "&lt;"},
		{"processing instruction", "<?x?>", "markup.syntax", "stray"},
		{"declaration", "<![CDATA[x]]>", "markup.syntax", "<!"},
		{"comment", "<!-- a", "markup.syntax", "unterminated comment"},
		{"abrupt comment", "<!--> a -->", "markup.syntax", "browsers end this comment"},
		{"tag", "<div ", "markup.syntax", "unterminated <div tag"},
		{"tag name", "<a<b></a<b>", "markup.syntax", "malformed tag name"},
		{"tag into tag", "<div <p></p>", "markup.syntax", "inside a tag"},
		{"lone slash", "<div / a></div>", "markup.syntax", "inside a tag"},
		{"open quote", `<a title="x></a>`, "markup.syntax", "never closed"},
		{"joined attributes", `<a x="1"y="2"></a>`, "markup.syntax", "space"},
		{"raw text", "<script>a", "markup.syntax", "<script> is never closed"},
		{"raw close", "<style></style x></style>", "markup.syntax", "malformed close tag"},
		{"empty close", "</>", "markup.syntax", "malformed close tag"},
		{"too deep", strings.Repeat("<i>", 600), "markup.syntax", "nested"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := markup.Parse("boards/a.html", tt.source)
			var f *fault.Error
			if !errors.As(err, &f) {
				t.Fatalf("want a fault, got %v", err)
			}
			if f.Kind != fault.Invalid || f.Code != tt.code || f.Fix == "" {
				t.Errorf("got %s %s fix %q: %s", f.Kind, f.Code, f.Fix, f.Message)
			}
			if !strings.Contains(f.Error(), tt.message) {
				t.Errorf("%q does not contain %q", f.Error(), tt.message)
			}
		})
	}
}

func TestParse_acceptsAndRendersBack(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"text with less than", "a < b <3", "a &lt; b &lt;3"},
		{"entities", `<p title='a &amp; "b"'>&lt;x&gt;</p>`, `<p title="a &amp; &quot;b&quot;">&lt;x&gt;</p>`},
		{"bare and void", `<input disabled type = "text"><br/>`, `<input disabled type="text"><br>`},
		{"svg", `<svg viewBox="0 0 1 1"><linearGradient/><path d="M0"/></svg>`, `<svg viewBox="0 0 1 1"><linearGradient></linearGradient><path d="M0"></path></svg>`},
		{"math", `<math><mi/></math>`, `<math><mi></mi></math>`},
		{"foreignObject", `<svg><foreignObject><div></div></foreignObject><a><a></a></a></svg>`, ""},
		{"raw text", `<script>if (a<b && "</scripts>") {}</script><style>a>b{}</style>`, ""},
		{"escapable raw text", `<textarea><p> &amp;</textarea><title></title>`, `<textarea>&lt;p&gt; &amp;</textarea><title></title>`},
		{"comment", "<!-- a <div> -->", ""},
		{"custom element", `<c-button label="Pay"></c-button>`, ""},
		{"div in button in p", `<p><button><div></div></button></p>`, ""},
		{"tbody", `<table><tbody><tr><td><p></p></td></tr></tbody></table>`, ""},
		{"space before close", "<p></p >", "<p></p>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			if want == "" {
				want = tt.source
			}
			if got := markup.Render(parse(t, tt.source).Children); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestParse_keepsSourcePositions(t *testing.T) {
	source := "<main>\n ñ<p id=\"a\" hidden>x</p><img></main>"
	d := parse(t, source)
	p, img := find(t, d, "p"), find(t, d, "img")
	if got := source[p.Start:p.OpenEnd]; got != `<p id="a" hidden>` {
		t.Errorf("open tag %q", got)
	}
	if got := source[p.CloseStart:p.End]; got != "</p>" {
		t.Errorf("close tag %q", got)
	}
	if got := source[p.Attrs[0].Start:p.Attrs[0].End] + "|" + source[p.Attrs[1].Start:p.Attrs[1].End]; got != `id="a"|hidden` {
		t.Errorf("attributes %q", got)
	}
	if img.OpenEnd != img.End || img.CloseStart != img.End {
		t.Errorf("void offsets %+v", img)
	}
	if line, column := d.Position(p.Start); line != 2 || column != 3 {
		t.Errorf("position %d:%d", line, column)
	}
	if line, column := (&markup.Document{Source: source}).Position(7); line != 2 || column != 1 {
		t.Errorf("position of a line start %d:%d", line, column)
	}
}

func TestNode_readsAndChangesTheTree(t *testing.T) {
	d := parse(t, `<div id="a"><h1>Your
  <b>ca</b>rt</h1><p>now<br>here</p><script>x()</script><!-- no --></div>`)
	div := d.Children[0]
	if got := div.InnerText(); got != "Your cart now here" {
		t.Errorf("InnerText %q", got)
	}
	var tags []string
	for n := range div.Elements() {
		tags = append(tags, n.Tag)
	}
	if want := []string{"div", "h1", "b", "p", "br", "script"}; !slices.Equal(tags, want) {
		t.Errorf("elements %v", tags)
	}
	for range div.Elements() {
		break
	}
	clone := div.Clone()
	clone.SetAttr("id", "b")
	clone.SetAttr("class", "c")
	clone.RemoveAttr("missing")
	if v, ok := div.Attr("id"); v != "a" || !ok {
		t.Errorf("the original changed: %q", v)
	}
	if clone.Parent != nil || clone.Children[0].Parent != clone {
		t.Error("wrong parents")
	}
	clone.RemoveAttr("id")
	if _, ok := clone.Attr("id"); ok {
		t.Error("id was not removed")
	}
	if got := markup.Render([]*markup.Node{clone}); !strings.HasPrefix(got, `<div class="c"><h1>`) {
		t.Errorf("rendered %q", got)
	}
	script := find(t, d, "script")
	if got := markup.Render(script.Children); got != "x()" {
		t.Errorf("script children %q", got)
	}
}

func TestParse_readsEveryElementOfALargeBoard(t *testing.T) {
	d := parse(t, strings.Repeat(`<div class="row" data-id="r"><span>Total &amp; tax</span><img src="a.png"></div>`+"\n", 2500))
	count := 0
	for range d.Elements() {
		count++
	}
	if count != 7500 {
		t.Errorf("%d elements", count)
	}
}

func BenchmarkParse(b *testing.B) {
	source := strings.Repeat(`<div class="row" data-id="r"><span>Total &amp; tax</span><img src="a.png"></div>`+"\n", 2500)
	b.SetBytes(int64(len(source)))
	for b.Loop() {
		if _, err := markup.Parse("a", source); err != nil {
			b.Fatal(err)
		}
	}
}

func equal(a, b *markup.Node) bool {
	sameAttr := func(x, y markup.Attr) bool { return x.Name == y.Name && x.Value == y.Value && x.Bare == y.Bare }
	return a.Kind == b.Kind && a.Tag == b.Tag && a.Text == b.Text &&
		slices.EqualFunc(a.Attrs, b.Attrs, sameAttr) && slices.EqualFunc(a.Children, b.Children, equal)
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"", "a < b", "<p>x</p>", `<a href='"' b>&amp;lt;</a>`, "<svg><path/></svg>", "<!-- c -->",
		"<script></script><textarea></textarea>", "<div><br></div>", "<", "<a", "</a>", "<!doctype>",
		"<style></STYLE>", "a<!---->b", "<p/>", "<i a=\"1\"\n/>",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		d, err := markup.Parse("a", source)
		if err != nil {
			return
		}
		rendered := markup.Render(d.Children)
		again, err := markup.Parse("a", rendered)
		if err != nil {
			t.Fatalf("%q rendered as %q: %v", source, rendered, err)
		}
		if !slices.EqualFunc(d.Children, again.Children, equal) {
			t.Fatalf("%q rendered as %q reads differently", source, rendered)
		}
	})
}

func TestParse_rejectsNestingsThatBrowsersRewrite(t *testing.T) {
	tests := []struct{ source, fix string }{
		{`<table><div>x</div></table>`, "<td>"},
		{`<table>x</table>`, "<td>"},
		{`<table><tbody><div></div></tbody></table>`, "<td>"},
		{`<table><tbody><tr><p></p></tr></tbody></table>`, "<td>"},
		{`<table><col></table>`, "<colgroup>"},
		{`<table><td></td></table>`, "<tbody>"},
		{`<div><td>x</td></div>`, "<tr>"},
		{`<div><tr></tr></div>`, "<tbody>"},
		{`<div><tbody></tbody></div>`, "<table>"},
		{`<ul><li>a<li>b</li></li></ul>`, "</li>"},
		{`<ul><li><div><li>b</li></div></li></ul>`, "</li>"},
		{`<dl><dt><dd>b</dd></dt></dl>`, "</dt>"},
		{`<h1><h2>x</h2></h1>`, "</h1>"},
		{`<select><option><option></option></option></select>`, "</option>"},
		{`<image></image>`, "<img>"},
		{`<svg><div>x</div></svg>`, "<foreignObject>"},
		{`<svg><g><span></span></g></svg>`, "<foreignObject>"},
	}
	for _, tt := range tests {
		_, err := markup.Parse("boards/a.html", tt.source)
		var f *fault.Error
		if !errors.As(err, &f) || f.Code != "markup.nesting" || !strings.Contains(f.Fix, tt.fix) {
			t.Errorf("%s: got %v", tt.source, err)
		}
	}
}

func TestParse_keepsNestingsThatBrowsersKeep(t *testing.T) {
	for _, source := range []string{
		`<table><caption>a</caption><colgroup><col></colgroup><thead><tr><th>a</th></tr></thead><tbody> <tr><td>b</td></tr></tbody></table>`,
		`<tr><td>a component root</td></tr>`,
		`<td>a component root</td>`,
		`<li>a component root</li>`,
		`<table><tbody><c-row></c-row><slot><tr></tr></slot><sc-for><tr></tr></sc-for><template><div></div></template></tbody></table>`,
		`<c-table><tr></tr></c-table>`,
		`<ul><li>a<ul><li>b</li></ul></li></ul>`,
		`<ol><li><table><tbody><tr><td><li>x</li></td></tr></tbody></table></li></ol>`,
		`<dl><dt>a</dt><dd><dl><dt>b</dt></dl></dd></dl>`,
		`<h1><span><h2>x</h2></span></h1>`,
		`<select><optgroup label="a"><option>b</option></optgroup></select>`,
		`<svg><title><b>a</b></title><foreignObject><div></div></foreignObject><a><text>x</text></a></svg>`,
		`<math><mtext><b>a</b></mtext></math>`,
	} {
		if _, err := markup.Parse("boards/a.html", source); err != nil {
			t.Errorf("%s: %v", source, err)
		}
	}
}

func TestParse_readsCDATAInsideSVGAsText(t *testing.T) {
	d := parse(t, `<svg><text><![CDATA[a<b]]></text></svg>`)
	if got := markup.Render(d.Children); got != `<svg><text>a&lt;b</text></svg>` {
		t.Errorf("got %s", got)
	}
}

func TestParse_decodesAttributesAsBrowsersDo(t *testing.T) {
	tests := []struct{ written, want string }{
		{`?a=1&section=2&copy=3&lt=4&times=5`, `?a=1&section=2&copy=3&lt=4&times=5`},
		{`x&notin=1&ampersand&notit;`, `x&notin=1&ampersand&notit;`},
		{`&amp; &lt;b&gt; &copy &copy; &notin; &semi; &#65; &#x41z &foo; & &`, "& <b> © © ∉ ; A Az &foo; & &"},
	}
	for _, tt := range tests {
		d := parse(t, `<a title="`+tt.written+`">x</a>`)
		if got, _ := find(t, d, "a").Attr("title"); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.written, got, tt.want)
		}
	}
}
