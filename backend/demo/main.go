package main

import (
	"context"
	"fmt"
)

func main() {
	fmt.Println("Hello, World!")

	context.WithValue(context.Background(), "userId", 123)
}
