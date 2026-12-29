package stylesheet_test

import (
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/stylesheet"
)

func TestScope(t *testing.T) {
	cases := map[string]struct{ css, want string }{
		"a class":             {`.a{x:y}`, `R .a,R.a{x:y}`},
		"a tag":               {`button.a:hover{}`, `R button.a:hover,buttonR.a:hover{}`},
		"any element":         {`*::before{}`, `R *::before,*R::before{}`},
		"a list":              {`.a, .b > i{}`, `R .a,R.a,R .b > i,R.b > i{}`},
		"commas in brackets":  {`:is(.a, .b)[x=","]{}`, `R :is(.a, .b)[x=","],R:is(.a, .b)[x=","]{}`},
		"the root by name":    {`:scope > p{} &.on{}`, "R > p{}\nR.on{}"},
		"a leading child":     {`> p{}`, `R > p{}`},
		"inside media":        {`@media (width > 1px){.a{} .b{}}`, "@media (width > 1px){R .a,R.a{}\nR .b,R.b{}\n}"},
		"keyframes stay":      {`@keyframes k{from{x:y}}`, `@keyframes k{from{x:y}}`},
		"statements stay":     {`@import "a;b.css";.a{}`, `@import "a;b.css";R .a,R.a{}`},
		"nested rules stay":   {`.a{&:hover{x:y} b{x:y}}`, `R .a,R.a{&:hover{x:y} b{x:y}}`},
		"comments go":         {`/* .z{ */.a{}`, `R .a,R.a{}`},
		"braces in a string":  {`.a{content:"}"}.b{}`, "R .a,R.a{content:\"}\"}\nR .b,R.b{}"},
		"nothing comes empty": {``, ``},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := strings.TrimSpace(stylesheet.Scope(c.css, "R")); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}
