// SPDX-License-Identifier: BSD-2-Clause

package tap_test

import (
	"fmt"
	"strings"

	"github.com/ricardobranco777/tap2junit/tap"
)

func ExampleParse() {
	docs, err := tap.Parse(strings.NewReader("TAP version 13\n1..2\nok 1 - first\nnot ok 2 - second # TODO later\n"))
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, t := range docs[0].Tests {
		fmt.Printf("%d ok=%v %q %s %q\n", t.Number, t.OK, t.Description, t.Directive, t.Reason)
	}
	fmt.Println("problems:", len(docs[0].Problems))
	// Output:
	// 1 ok=true "first"  ""
	// 2 ok=false "second" TODO "later"
	// problems: 0
}
