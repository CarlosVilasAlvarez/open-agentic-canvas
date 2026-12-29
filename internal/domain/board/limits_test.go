package board_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

func expand(t *testing.T, source string, components ...string) error {
	t.Helper()
	kit := board.Kit{Components: map[string]*board.Component{}}
	for i, text := range components {
		name := fmt.Sprintf("k%d", i)
		c, err := board.ParseComponent(name, name+".html", text)
		if err != nil {
			t.Fatal(err)
		}
		kit.Components[name] = c
	}
	b, err := board.Parse("a", "a.html", source)
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.Expand(kit)
	return err
}

func TestExpand_refusesComponentsThatMultiplyWithoutEnd(t *testing.T) {
	const depth = 40
	var twice, text, slots []string
	for i := range depth {
		next := fmt.Sprintf("c-k%d", i+1)
		twice = append(twice, fmt.Sprintf("<div><%s></%s><%s></%s></div>", next, next, next, next))
		text = append(text, fmt.Sprintf(`<script type="application/json" data-props>{"p":"x"}</script><div><%s p="{{p}}{{p}}"></%s></div>`, next, next))
		slots = append(slots, fmt.Sprintf("<div><%s><slot></slot><slot></slot></%s></div>", next, next))
	}
	leaf := `<script type="application/json" data-props>{"p":"x"}</script><div><slot></slot>{{p}}</div>`
	cases := map[string]struct {
		board      string
		components []string
	}{
		"instances": {"<c-k0></c-k0>", append(twice, leaf)},
		"props":     {"<c-k0></c-k0>", append(text, leaf)},
		"slots":     {"<c-k0><b>x</b></c-k0>", append(append([]string{"<div><c-k1><slot></slot></c-k1></div>"}, slots[1:]...), leaf)},
	}
	for name, c := range cases {
		err := expand(t, c.board, c.components...)
		var f *fault.Error
		if !errors.As(err, &f) || f.Code != "component.too_large" || f.Fix == "" {
			t.Errorf("%s: got %.300v", name, err)
		}
	}
}

func TestExpand_allowsALargeBoardWrittenByHand(t *testing.T) {
	if err := expand(t, "<ul>"+strings.Repeat("<li>x</li>", 60_000)+"</ul>"); err != nil {
		t.Error(err)
	}
}

func TestParse_numbersRepeatedNamesInOrder(t *testing.T) {
	b, err := board.Parse("a", "a.html", `<ul><li data-id="li-3"></li><li></li><li></li><li></li><li data-id="li-5"></li><li></li></ul>`)
	if err != nil {
		t.Fatal(err)
	}
	want := "ul li-3 li li-2 li-4 li-5 li-6"
	if got := strings.Join(b.Names(), " "); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Quadratic naming takes minutes at this size.
func TestParse_namesManyAlikeElements(t *testing.T) {
	b, err := board.Parse("a", "a.html", "<ul>"+strings.Repeat("<li></li>", 100_000)+"</ul>")
	if err != nil || len(b.Names()) != 100_001 {
		t.Fatal(err)
	}
}

func TestBuild_keepsStylesInsideTheirElement(t *testing.T) {
	b, err := board.Parse("a", "a.html", "<p>x</p>")
	if err != nil {
		t.Fatal(err)
	}
	built, err := b.Build(board.Kit{Styles: `p::after{content:"</STYLE></Style><img>"}`}, board.View{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(built.HTML, `content:"<\/STYLE><\/Style><img>"`) {
		t.Errorf("got %s", built.HTML)
	}
}

func TestParse_readsTheSharedRepeats(t *testing.T) {
	for source, ok := range map[string]bool{"año, número in años": true, "item,i in(list)": true, "rowin rows": false} {
		_, err := board.Parse("a", "a.html", `<ul><li data-each="`+source+`">x</li></ul>`)
		if (err == nil) != ok {
			t.Errorf("%s: %v", source, err)
		}
	}
}

func TestExpand_refusesTextThatFillsTheMemory(t *testing.T) {
	kit := board.Kit{Components: components(t, map[string]string{
		"a": `<script type="application/json" data-props>{"a":""}</script><i title="` + strings.Repeat("{{a}}", 5000) + `">x</i>`,
	})}
	_, err := parse(t, `<c-a a="`+strings.Repeat("A", 100_000)+`"></c-a>`).Expand(kit)
	if codeOf(err) != "component.too_large" {
		t.Error(err)
	}
}
