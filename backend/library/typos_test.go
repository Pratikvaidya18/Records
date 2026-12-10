package library

import (
	"regexp"
	"strings"
	"testing"
)

// Misspellings reported on printed registers (staging df35729: "Certifide",
// "Conmmennceing Time", "From--- To-----") and the others found with them
// must not come back in printed text (titles, column and header labels).
// tools/catalogue/typo_fixes.py corrects them.
func TestCatalogueHasNoKnownTypos(t *testing.T) {
	lib, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	bad := regexp.MustCompile(`(?i)\b(certifide|cerified|conmmennceing|abolotion|againet|againts|amout|deprtment|estabishment|establishlnent|establshments|imprssion|intermptions|labouer|locaton|overtie|overtimr|ovetime|receit|registsration|remarkrks|servie|signatue|socident|tehasil|thumk)\b|From-+ To-+`)
	for _, e := range lib.All() {
		texts := append([]string{e.Title}, e.TitleLines...)
		for _, c := range e.Columns {
			texts = append(texts, c.Label, c.Group)
		}
		for _, h := range e.HeaderFields {
			texts = append(texts, h.Label)
		}
		for _, s := range texts {
			if m := bad.FindString(s); m != "" {
				t.Errorf("%s: %q in %q", e.ID, m, strings.TrimSpace(s))
			}
		}
	}
}
