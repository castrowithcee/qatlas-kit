// Program example is the sample application of the release dry run: a Go program with a small C part.
package main

/*
int example_answer(void);
*/
import "C"

import "fmt"

var version = "dev"

func main() {
	fmt.Printf("example-tool %s, C answer %d\n", version, int(C.example_answer()))
}
