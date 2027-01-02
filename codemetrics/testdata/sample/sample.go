// Package sample is invented.
// It has two comment lines.
package sample

/*
Block comment
of three lines.
*/
import "fmt"

func main() {
	s := "// not a comment"
	t := `/* also
// not a comment */`
	r := '"'
	fmt.Println(s, t, r) /* inline */
}
