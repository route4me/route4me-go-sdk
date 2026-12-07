// Command startup-sdk adds SDK package initialization to the startup comparator.
package main

import (
	"fmt"

	_ "github.com/route4me/route4me-go-sdk"
)

func main() {
	fmt.Println("ready")
}
