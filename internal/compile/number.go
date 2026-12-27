package compile

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// numberHeadings numbers the headings of the sections and remembers the numbers.
func (c *compiler) numberHeadings(lines []*line) {
	for _, l := range lines {
		if l.section == "" {
			continue
		}
		n := len(c.sections) + 1
		c.sections[l.section] = n
		title := strings.TrimLeft(strings.TrimPrefix(l.lead, "##"), " \t")
		l.lead = fmt.Sprintf("## %d. %s", n, title)
	}
}

var listItem = regexp.MustCompile(`^ *1\.([ \t]|$)`)

// list is a numbered list that can still go on.
type list struct {
	indent int // of its markers, as written in the source
	count  int
}

// wider is how many characters the current marker has more than "1.".
func (l list) wider() int { return len(strconv.Itoa(l.count)) - 1 }

// numberLists counts the items written "1." and indents what belongs to an item whose marker
// became wider: its further lines, with the lists and the code blocks in it.
func numberLists(lines []*line) {
	var open []list // from the outermost to the innermost
	for _, l := range lines {
		if l.Blank() {
			continue
		}
		item := false
		// A code block belongs to the item that its opening line belongs to, whatever is in it.
		if !l.Fenced || l.Opens {
			indent := len(l.Raw()) - len(strings.TrimLeft(l.Raw(), " "))
			item = !l.Fenced && listItem.MatchString(l.Raw())
			for len(open) > 0 {
				last := open[len(open)-1]
				if indent > last.indent || indent == last.indent && item {
					break
				}
				open = open[:len(open)-1]
			}
			if item && (len(open) == 0 || open[len(open)-1].indent < indent) {
				open = append(open, list{indent: indent})
			}
		}
		around := open
		if item {
			around = open[:len(open)-1]
			this := &open[len(open)-1]
			this.count++
			l.lead = strings.Replace(l.lead, "1.", strconv.Itoa(this.count)+".", 1)
		}
		for _, o := range around {
			l.indent += o.wider()
		}
	}
}
