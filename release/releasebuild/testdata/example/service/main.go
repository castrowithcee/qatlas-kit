// Program service is the sample application of the release dry run for a system service that also installs
// for one user.
package main

import "fmt"

var version = "dev"

func main() { fmt.Println("example-tool", version) }
